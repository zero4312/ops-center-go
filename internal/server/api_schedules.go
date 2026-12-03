package server

import (
	"database/sql"
	"strconv"
	"time"
)

type timeTime = time.Time

func parseTime(s, layout string) (time.Time, error) { return time.Parse(layout, s) }

func sqlString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

type policyIn struct {
	Name              string   `json:"name"`
	Action            string   `json:"action"`
	Scope             string   `json:"scope"`
	TargetAppID       *int64   `json:"target_app_id"`
	TargetResourceIDs []int64  `json:"target_resource_ids"`
	CronExpr          string   `json:"cron_expr"`
	Timezone          string   `json:"timezone"`
	Enabled           *bool    `json:"enabled"`
	EndDate           *string  `json:"end_date"`
	Ordered           *bool    `json:"ordered"`
	Remark            string   `json:"remark"`
}

func (s *Server) policyOut(p *SchedulePolicy) map[string]any {
	targetDesc := ""
	if p.Scope == "app" && p.TargetAppID.Valid {
		targetDesc = nameByID(s.db, "applications", p.TargetAppID)
		if targetDesc == "" {
			targetDesc = "app#" + itoa(int(p.TargetAppID.Int64))
		}
	} else if p.Scope == "resource" {
		targetDesc = itoa(len(jsonInt64List(p.TargetResourceIDs))) + " 个指定资源"
	}
	label := "节省关机"
	if p.Action == "start" {
		label = "开机"
	}
	return map[string]any{
		"id": p.ID, "name": p.Name, "action": p.Action, "action_label": label,
		"scope": p.Scope, "target_app_id": intOrZero(p.TargetAppID),
		"target_resource_ids": jsonInt64List(p.TargetResourceIDs),
		"target_desc": targetDesc, "cron_expr": p.CronExpr, "timezone": p.Timezone,
		"enabled": p.Enabled, "end_date": timeValue(p.EndDate), "ordered": p.Ordered,
		"last_run_at": timeValue(p.LastRunAt), "next_run_at": timeValue(p.NextRunAt),
		"last_status": p.LastStatus, "last_task_id": intOrZero(p.LastTaskID),
		"remark": p.Remark, "created_by": p.CreatedBy, "created_at": timeValue(p.CreatedAt),
	}
}

func (s *Server) listPolicies(c *Context) {
	rows, err := s.db.Query(`SELECT ` + policyCols + ` FROM schedule_policies ORDER BY id DESC`)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err == nil {
			items = append(items, s.policyOut(p))
		}
	}
	rows.Close()
	c.JSON(200, map[string]any{"items": items})
}

func parseEndDate(raw *string) (any, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := timeParse(*raw, layout); err == nil {
			return t.UTC(), nil
		}
	}
	return nil, errInvalidDate
}

var errInvalidDate = &dateError{}

type dateError struct{}
func (e *dateError) Error() string { return "日期格式非法" }

func timeParse(s, layout string) (timeTime, error) { return parseTime(s, layout) }

func (s *Server) createPolicy(c *Context) {
	var body policyIn
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if body.Name == "" {
		fail(c, 400, "策略名称不能为空")
		return
	}
	if body.Action != "start" && body.Action != "stop" {
		fail(c, 400, "action 只能是 start 或 stop")
		return
	}
	if body.Scope == "" {
		body.Scope = "app"
	}
	if body.Timezone == "" {
		body.Timezone = "Asia/Shanghai"
	}
	if err := validateCron(body.CronExpr, body.Timezone); err != nil {
		fail(c, 400, err.Error())
		return
	}
	if body.Scope == "app" && (body.TargetAppID == nil || *body.TargetAppID == 0) {
		fail(c, 400, "scope=app 时必须指定 target_app_id")
		return
	}
	if body.Scope == "resource" && len(body.TargetResourceIDs) == 0 {
		fail(c, 400, "scope=resource 时必须指定 target_resource_ids")
		return
	}
	endDate, err := parseEndDate(body.EndDate)
	if err != nil {
		fail(c, 400, "end_date 格式非法")
		return
	}
	enabled, ordered := true, true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	if body.Ordered != nil {
		ordered = *body.Ordered
	}
	res, err := s.db.Exec(`INSERT INTO schedule_policies(name,action,scope,target_app_id,target_resource_ids,cron_expr,timezone,enabled,end_date,ordered,last_status,remark,created_by,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,'',?,?,?)`,
		body.Name, body.Action, body.Scope, nullable(*int64Ptr(body.TargetAppID)),
		marshalJSON(body.TargetResourceIDs), body.CronExpr, body.Timezone, enabled,
		endDate, ordered, body.Remark, currentUser(c).Username, dbNow())
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	s.rebuildJobs()
	s.writeAudit(currentUser(c).Username, "create_policy", body.Name, body.Action+" @ "+body.CronExpr, clientIP(c), "success")
	c.JSON(201, map[string]any{"id": id, "message": "定时策略已创建"})
}

func int64Ptr(v *int64) *int64 {
	if v == nil {
		zero := int64(0)
		return &zero
	}
	return v
}

func (s *Server) updatePolicy(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "策略 ID 非法")
		return
	}
	p, err := s.getPolicy(id)
	if err != nil {
		fail(c, 404, "策略不存在")
		return
	}
	var raw map[string]any
	if err := c.ShouldBindJSON(&raw); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if v, ok := raw["name"]; ok {
		p.Name = asStr(v)
	}
	if v, ok := raw["action"]; ok {
		if asStr(v) != "start" && asStr(v) != "stop" {
			fail(c, 400, "action 只能是 start 或 stop")
			return
		}
		p.Action = asStr(v)
	}
	if v, ok := raw["scope"]; ok {
		p.Scope = asStr(v)
	}
	if v, ok := raw["cron_expr"]; ok {
		p.CronExpr = asStr(v)
	}
	if v, ok := raw["timezone"]; ok {
		p.Timezone = asStr(v)
	}
	if p.Timezone == "" {
		p.Timezone = "Asia/Shanghai"
	}
	if err := validateCron(p.CronExpr, p.Timezone); err != nil {
		fail(c, 400, err.Error())
		return
	}
	if v, ok := raw["target_app_id"]; ok {
		if v == nil {
			p.TargetAppID.Valid = false
		} else {
			p.TargetAppID = nullInt(toInt64(v))
		}
	}
	if v, ok := raw["target_resource_ids"]; ok {
		p.TargetResourceIDs = sqlString(marshalJSON(v))
	}
	if v, ok := raw["enabled"]; ok {
		if b, ok := v.(bool); ok {
			p.Enabled = b
		}
	}
	if v, ok := raw["ordered"]; ok {
		if b, ok := v.(bool); ok {
			p.Ordered = b
		}
	}
	if v, ok := raw["remark"]; ok {
		p.Remark = asStr(v)
	}
	if v, ok := raw["end_date"]; ok {
		if v == nil {
			p.EndDate.Valid = false
		} else if s, ok := v.(string); ok {
			end, err := parseEndDate(&s)
			if err != nil {
				fail(c, 400, "end_date 格式非法")
				return
			}
			if end == nil {
				p.EndDate.Valid = false
			} else {
				p.EndDate = NullTime{Time: end.(timeTime), Valid: true}
			}
		}
	}
	_, err = s.db.Exec(`UPDATE schedule_policies SET name=?,action=?,scope=?,target_app_id=?,target_resource_ids=?,cron_expr=?,timezone=?,enabled=?,end_date=?,ordered=?,remark=? WHERE id=?`,
		p.Name, p.Action, p.Scope, nullable(p.TargetAppID.Int64), p.TargetResourceIDs.String,
		p.CronExpr, p.Timezone, p.Enabled, endDateArg(p.EndDate), p.Ordered, p.Remark, id)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	s.rebuildJobs()
	s.writeAudit(currentUser(c).Username, "update_policy", p.Name, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已更新"})
}

func (s *Server) deletePolicy(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "策略 ID 非法")
		return
	}
	p, err := s.getPolicy(id)
	if err != nil {
		fail(c, 404, "策略不存在")
		return
	}
	_, _ = s.db.Exec(`DELETE FROM schedule_policies WHERE id=?`, id)
	s.rebuildJobs()
	s.writeAudit(currentUser(c).Username, "delete_policy", p.Name, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已删除策略 " + p.Name})
}

func (s *Server) togglePolicy(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "策略 ID 非法")
		return
	}
	p, err := s.getPolicy(id)
	if err != nil {
		fail(c, 404, "策略不存在")
		return
	}
	p.Enabled = !p.Enabled
	_, _ = s.db.Exec(`UPDATE schedule_policies SET enabled=? WHERE id=?`, p.Enabled, id)
	s.rebuildJobs()
	msg := "已停用"
	if p.Enabled {
		msg = "已启用"
	}
	s.writeAudit(currentUser(c).Username, "toggle_policy", p.Name, msg, clientIP(c), "success")
	c.JSON(200, map[string]any{"enabled": p.Enabled, "message": msg})
}

func (s *Server) runPolicy(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "策略 ID 非法")
		return
	}
	p, err := s.getPolicy(id)
	if err != nil {
		fail(c, 404, "策略不存在")
		return
	}
	taskID, err := s.triggerPolicyNow(id)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	s.writeAudit(currentUser(c).Username, "run_policy_now", p.Name, "生成任务 #"+strconv.FormatInt(taskID, 10), clientIP(c), "success")
	c.JSON(200, map[string]any{"task_id": taskID, "message": "已立即触发"})
}

func (s *Server) listScheduleLogs(c *Context) {
	limit := c.QueryInt("limit", 100)
	if limit < 1 || limit > 1000 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT ` + logCols + ` FROM schedule_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		l, err := scanScheduleLog(rows)
		if err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": l.ID, "policy_id": intOrZero(l.PolicyID), "policy_name": l.PolicyName,
			"task_id": intOrZero(l.TaskID), "fired_at": timeValue(l.FiredAt),
			"status": l.Status, "total": l.Total, "succeed": l.Succeed,
			"failed": l.Failed, "skipped": l.Skipped, "message": l.Message,
		})
	}
	rows.Close()
	c.JSON(200, map[string]any{"items": items})
}

func endDateArg(t NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC()
}
