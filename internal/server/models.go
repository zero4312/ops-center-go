package server

import (
	"database/sql"
	"strings"
	"time"
)

// NullTime 兼容 MySQL DATETIME NULL；扫描 parseTime=true 得到的 time.Time。
type NullTime struct {
	Time  time.Time
	Valid bool
}

func (n *NullTime) Scan(v any) error {
	if v == nil {
		n.Valid = false
		return nil
	}
	switch x := v.(type) {
	case time.Time:
		n.Time, n.Valid = x, true
	case []byte:
		t, err := parseDBTime(string(x))
		if err != nil {
			return err
		}
		n.Time, n.Valid = t, true
	case string:
		t, err := parseDBTime(x)
		if err != nil {
			return err
		}
		n.Time, n.Valid = t, true
	default:
		n.Valid = false
	}
	return nil
}

func parseDBTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{
		"2006-01-02 15:04:05.999999", "2006-01-02 15:04:05",
		time.RFC3339Nano, time.RFC3339,
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, nil
}

func timeValue(t NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC().Format("2006-01-02T15:04:05")
}

func sqlBool(b bool) any { return b }

type User struct {
	ID           int64
	Username     string
	PasswordHash string
	FullName     string
	Role         string
	Email        string
	Enabled      bool
	LastLoginAt  NullTime
	CreatedAt    NullTime
}

type CloudAccount struct {
	ID                  int64
	Name                string
	Provider            string
	Region              string
	AccessKeyID         string
	AccessKeySecretEnc  string
	VPCIDsJSON          sql.NullString
	Remark              string
	Enabled             bool
	LastCheckAt         NullTime
	LastCheckOK         sql.NullBool
	LastCheckMsg        string
	LastSyncAt          NullTime
	LastSyncMsg         string
	CreatedAt           NullTime
}

type Application struct {
	ID        int64
	Name      string
	Code      string
	Owner     string
	Remark    string
	Enabled   bool
	CreatedAt NullTime
}

type Resource struct {
	ID                int64
	AccountID         int64
	AutoAppID         sql.NullInt64
	ManualAppID       sql.NullInt64
	EffectiveAppID    sql.NullInt64
	ResourceID        string
	ResourceName      string
	ResourceType      string
	Provider          string
	Region            string
	Zone              string
	Status            string
	Env               string
	Spec              string
	EngineVersion     string
	CPU               sql.NullInt64
	MemoryGB          sql.NullInt64
	ChargeType        string
	PrivateIP         string
	VPCID             string
	TagsJSON          sql.NullString
	StopSaving        sql.NullBool
	StopSavingReason  string
	Managed           bool
	DeletedOnCloud    bool
	ReleasedAt        NullTime
	LastSyncAt        NullTime
	CreatedAt         NullTime
}

func (r *Resource) powerState() string {
	s := strings.ToLower(r.Status)
	switch s {
	case "running", "starting", "pending":
		return "running"
	case "stopped", "stopping", "shutdown":
		return "stopped"
	}
	return "other"
}

type OperationTask struct {
	ID           int64
	Action       string
	Scope        string
	TargetAppID  sql.NullInt64
	Trigger      string
	PolicyID     sql.NullInt64
	Operator     string
	Status       string
	Total        int
	Succeed      int
	Failed       int
	Skipped      int
	StartedAt    NullTime
	FinishedAt   NullTime
	CreatedAt    NullTime
	ClosedAt     NullTime
	CloseTaskID  sql.NullInt64
}

type TaskItem struct {
	ID               int64
	TaskID           int64
	ResourceID       sql.NullInt64
	CloudResourceID  string
	ResourceName     string
	ResourceType     string
	AccountName      string
	Status           string
	Message          string
	RequestID        string
	StartedAt        NullTime
	FinishedAt       NullTime
}

type SchedulePolicy struct {
	ID                int64
	Name              string
	Action            string
	Scope             string
	TargetAppID       sql.NullInt64
	TargetResourceIDs sql.NullString
	CronExpr          string
	Timezone          string
	Enabled           bool
	EndDate           NullTime
	Ordered           bool
	LastRunAt         NullTime
	NextRunAt         NullTime
	LastStatus        string
	LastTaskID        sql.NullInt64
	Remark            string
	CreatedBy         string
	CreatedAt         NullTime
}

type ScheduleLog struct {
	ID         int64
	PolicyID   sql.NullInt64
	PolicyName string
	TaskID     sql.NullInt64
	FiredAt    NullTime
	Status     string
	Total      int
	Succeed    int
	Failed     int
	Skipped    int
	Message    string
}

type AuditLog struct {
	ID        int64
	Username  string
	Action    string
	Target    string
	Detail    string
	ClientIP  string
	Result    string
	CreatedAt NullTime
}

type CloudResource struct {
	ResourceID    string
	ResourceName  string
	ResourceType  string
	Status        string
	Region        string
	Zone          string
	Spec          string
	EngineVersion string
	CPU           sql.NullInt64
	MemoryGB      sql.NullInt64
	ChargeType    string
	PrivateIP     string
	VPCID         string
	Tags          map[string]any
}

func nullInt(v int64) sql.NullInt64 {
	return sql.NullInt64{Int64: v, Valid: v != 0}
}

func intOrZero(v sql.NullInt64) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}

func boolOrNull(v sql.NullBool) any {
	if !v.Valid {
		return nil
	}
	return v.Bool
}
