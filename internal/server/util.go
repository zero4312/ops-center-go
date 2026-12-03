package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

func parseInt(s string) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(s), 10, 64)
}

func itoa(n int) string { return strconv.Itoa(n) }

type scanner interface {
	Scan(dest ...any) error
}

type Server struct {
	cfg     *Config
	db      *sql.DB
	crypt   *cryptor
	cron    *cron.Cron
	cronMu  sync.Mutex
	cronIDs  map[string]cron.EntryID
	cronSpecs map[string]string
}

func nowUTC() time.Time { return time.Now().UTC().Truncate(time.Second) }

func dbNow() time.Time { return nowUTC() }

func fail(c *Context, status int, detail string) {
	c.JSON(status, map[string]string{"detail": detail})
}

func parseID(c *Context, name string) (int64, error) {
	id, err := parseInt(c.Param(name))
	if err != nil {
		return 0, fmt.Errorf("%s 非法", name)
	}
	return id, nil
}

func clientIP(c *Context) string { return c.ClientIP() }

func jsonMap(raw sql.NullString) []string {
	if !raw.Valid || raw.String == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw.String), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func jsonInt64List(raw sql.NullString) []string {
	if !raw.Valid || raw.String == "" {
		return []string{}
	}
	var vals []any
	if err := json.Unmarshal([]byte(raw.String), &vals); err != nil {
		return []string{}
	}
	out := []string{}
	for _, v := range vals {
		switch x := v.(type) {
		case float64:
			out = append(out, strconv.FormatInt(int64(x), 10))
		case string:
			out = append(out, x)
		}
	}
	return out
}

func marshalJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *Server) writeAudit(username, action, target, detail, ip, result string) {
	if result == "" {
		result = "success"
	}
	_, err := s.db.Exec(
		`INSERT INTO audit_logs(username,action,target,detail,client_ip,result,created_at) VALUES(?,?,?,?,?,?,?)`,
		username, action, target, detail, ip, result, dbNow(),
	)
	if err != nil {
		log.Printf("[audit] 写入失败: %v", err)
	}
}

const (
	userCols = `id,username,password_hash,full_name,role,email,enabled,last_login_at,created_at`
	accountCols = `id,name,provider,region,access_key_id,access_key_secret_enc,vpc_ids,remark,enabled,last_check_at,last_check_ok,last_check_msg,last_sync_at,last_sync_msg,created_at`
	appCols = `id,name,code,owner,remark,enabled,created_at`
	resourceCols = `id,account_id,auto_app_id,manual_app_id,effective_app_id,resource_id,resource_name,resource_type,provider,region,zone,status,env,spec,engine_version,cpu,memory_gb,charge_type,private_ip,vpc_id,tags,stop_saving,stop_saving_reason,managed,deleted_on_cloud,released_at,last_sync_at,created_at`
	taskCols = "id,action,scope,target_app_id,`trigger`,policy_id,operator,status,total,succeed,failed,skipped,started_at,finished_at,created_at,closed_at,close_task_id"
	itemCols = `id,task_id,resource_id,cloud_resource_id,resource_name,resource_type,account_name,status,message,request_id,started_at,finished_at`
	policyCols = `id,name,action,scope,target_app_id,target_resource_ids,cron_expr,timezone,enabled,end_date,ordered,last_run_at,next_run_at,last_status,last_task_id,remark,created_by,created_at`
	logCols = `id,policy_id,policy_name,task_id,fired_at,status,total,succeed,failed,skipped,message`
	auditCols = `id,username,action,target,detail,client_ip,result,created_at`
)

func scanUser(r scanner) (*User, error) {
	var u User
	err := r.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.FullName, &u.Role, &u.Email, &u.Enabled, &u.LastLoginAt, &u.CreatedAt)
	return &u, err
}

func scanAccount(r scanner) (*CloudAccount, error) {
	var a CloudAccount
	err := r.Scan(&a.ID, &a.Name, &a.Provider, &a.Region, &a.AccessKeyID, &a.AccessKeySecretEnc,
		&a.VPCIDsJSON, &a.Remark, &a.Enabled, &a.LastCheckAt, &a.LastCheckOK, &a.LastCheckMsg,
		&a.LastSyncAt, &a.LastSyncMsg, &a.CreatedAt)
	return &a, err
}

func scanApp(r scanner) (*Application, error) {
	var a Application
	err := r.Scan(&a.ID, &a.Name, &a.Code, &a.Owner, &a.Remark, &a.Enabled, &a.CreatedAt)
	return &a, err
}

func scanResource(r scanner) (*Resource, error) {
	var x Resource
	err := r.Scan(&x.ID, &x.AccountID, &x.AutoAppID, &x.ManualAppID, &x.EffectiveAppID,
		&x.ResourceID, &x.ResourceName, &x.ResourceType, &x.Provider, &x.Region, &x.Zone,
		&x.Status, &x.Env, &x.Spec, &x.EngineVersion, &x.CPU, &x.MemoryGB, &x.ChargeType,
		&x.PrivateIP, &x.VPCID, &x.TagsJSON, &x.StopSaving, &x.StopSavingReason,
		&x.Managed, &x.DeletedOnCloud, &x.ReleasedAt, &x.LastSyncAt, &x.CreatedAt)
	return &x, err
}

func scanTask(r scanner) (*OperationTask, error) {
	var t OperationTask
	err := r.Scan(&t.ID, &t.Action, &t.Scope, &t.TargetAppID, &t.Trigger, &t.PolicyID, &t.Operator,
		&t.Status, &t.Total, &t.Succeed, &t.Failed, &t.Skipped, &t.StartedAt, &t.FinishedAt,
		&t.CreatedAt, &t.ClosedAt, &t.CloseTaskID)
	return &t, err
}

func scanItem(r scanner) (*TaskItem, error) {
	var i TaskItem
	err := r.Scan(&i.ID, &i.TaskID, &i.ResourceID, &i.CloudResourceID, &i.ResourceName,
		&i.ResourceType, &i.AccountName, &i.Status, &i.Message, &i.RequestID,
		&i.StartedAt, &i.FinishedAt)
	return &i, err
}

func scanPolicy(r scanner) (*SchedulePolicy, error) {
	var p SchedulePolicy
	err := r.Scan(&p.ID, &p.Name, &p.Action, &p.Scope, &p.TargetAppID, &p.TargetResourceIDs,
		&p.CronExpr, &p.Timezone, &p.Enabled, &p.EndDate, &p.Ordered, &p.LastRunAt,
		&p.NextRunAt, &p.LastStatus, &p.LastTaskID, &p.Remark, &p.CreatedBy, &p.CreatedAt)
	return &p, err
}

func scanScheduleLog(r scanner) (*ScheduleLog, error) {
	var l ScheduleLog
	err := r.Scan(&l.ID, &l.PolicyID, &l.PolicyName, &l.TaskID, &l.FiredAt, &l.Status,
		&l.Total, &l.Succeed, &l.Failed, &l.Skipped, &l.Message)
	return &l, err
}

func scanAudit(r scanner) (*AuditLog, error) {
	var a AuditLog
	err := r.Scan(&a.ID, &a.Username, &a.Action, &a.Target, &a.Detail, &a.ClientIP, &a.Result, &a.CreatedAt)
	return &a, err
}

func (s *Server) getUserByID(id int64) (*User, error) {
	return scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
}

func (s *Server) getUserByName(name string) (*User, error) {
	return scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE username=?`, name))
}

func (s *Server) getAccount(id int64) (*CloudAccount, error) {
	return scanAccount(s.db.QueryRow(`SELECT `+accountCols+` FROM cloud_accounts WHERE id=?`, id))
}

func (s *Server) getApp(id int64) (*Application, error) {
	return scanApp(s.db.QueryRow(`SELECT `+appCols+` FROM applications WHERE id=?`, id))
}

func (s *Server) getResource(id int64) (*Resource, error) {
	return scanResource(s.db.QueryRow(`SELECT `+resourceCols+` FROM resources WHERE id=?`, id))
}

func (s *Server) getTask(id int64) (*OperationTask, error) {
	return scanTask(s.db.QueryRow(`SELECT `+taskCols+` FROM operation_tasks WHERE id=?`, id))
}

func (s *Server) getPolicy(id int64) (*SchedulePolicy, error) {
	return scanPolicy(s.db.QueryRow(`SELECT `+policyCols+` FROM schedule_policies WHERE id=?`, id))
}

func nameByID(db *sql.DB, table string, id sql.NullInt64) string {
	if !id.Valid || id.Int64 == 0 {
		return ""
	}
	var name string
	// table 仅由内部常量传入，避免注入
	if err := db.QueryRow(`SELECT name FROM `+table+` WHERE id=?`, id.Int64).Scan(&name); err != nil {
		return ""
	}
	return name
}

var errNotFound = errors.New("记录不存在")

func nullable(v any) any { return v }

func countRows(db *sql.DB, query string, args ...any) int {
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		return 0
	}
	return n
}

func jsonInt(v any) any {
	switch x := v.(type) {
	case int64:
		return x
	case sql.NullInt64:
		if x.Valid {
			return x.Int64
		}
	}
	return nil
}

func httpStatus(err error) int {
	if errors.Is(err, errNotFound) {
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}
