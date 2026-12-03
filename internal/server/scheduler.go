package server

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

var shanghai, _ = time.LoadLocation("Asia/Shanghai")

type syncConfig struct {
	Times        []string `json:"times"`
	WeekdaysOnly bool     `json:"weekdays_only"`
}

func (s *Server) initScheduler() {
	s.cron = cron.New(cron.WithLocation(shanghai))
	s.cronIDs = map[string]cron.EntryID{}
	s.cronSpecs = map[string]string{}
	s.cron.Start()
	s.rebuildJobs()
	log.Println("[scheduler] 调度器已启动（Asia/Shanghai）")
}

func (s *Server) rebuildJobs() {
	s.cronMu.Lock()
	defer s.cronMu.Unlock()
	if s.cron == nil {
		return
	}
	desired := map[string]string{}
	callbacks := map[string]func(){}

	rows, err := s.db.Query(`SELECT ` + policyCols + ` FROM schedule_policies`)
	if err == nil {
		for rows.Next() {
			p, err := scanPolicy(rows)
			if err != nil || !p.Enabled {
				continue
			}
			key := fmt.Sprintf("policy_%d", p.ID)
			desired[key] = p.CronExpr
			pid := p.ID
			callbacks[key] = func() { s.firePolicy(pid) }
			if p.Timezone != "" && p.Timezone != "Asia/Shanghai" {
				desired[key] = "CRON_TZ=" + p.Timezone + " " + p.CronExpr
			}
		}
		rows.Close()
	}

	cfg := s.loadSyncConfig()
	dow := "*"
	if cfg.WeekdaysOnly {
		dow = "1-5"
	}
	for i, t := range cfg.Times {
		parts := strings.Split(t, ":")
		if len(parts) != 2 {
			continue
		}
		var hh, mm int
		if _, err := fmt.Sscanf(t, "%d:%d", &hh, &mm); err != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
			continue
		}
		key := fmt.Sprintf("resource_auto_sync_%d", i+1)
		desired[key] = fmt.Sprintf("%d %d * * %s", mm, hh, dow)
		callbacks[key] = func() { s.runAutoSync() }
	}

	for key, id := range s.cronIDs {
		if spec, ok := desired[key]; !ok || spec != s.cronSpecs[key] {
			s.cron.Remove(id)
			delete(s.cronIDs, key)
			delete(s.cronSpecs, key)
		}
	}
	for key, spec := range desired {
		if _, exists := s.cronIDs[key]; exists {
			continue
		}
		cb := callbacks[key]
		id, err := s.cron.AddFunc(spec, cb)
		if err != nil {
			log.Printf("[scheduler] 注册 %s 失败（%s）: %v", key, spec, err)
			continue
		}
		s.cronIDs[key] = id
		s.cronSpecs[key] = spec
	}

	// 回写策略下次执行时间；停用策略清空
	rows2, err := s.db.Query(`SELECT ` + policyCols + ` FROM schedule_policies`)
	if err == nil {
		for rows2.Next() {
			p, err := scanPolicy(rows2)
			if err != nil {
				continue
			}
			key := fmt.Sprintf("policy_%d", p.ID)
			if !p.Enabled {
				_, _ = s.db.Exec(`UPDATE schedule_policies SET next_run_at=NULL WHERE id=?`, p.ID)
				continue
			}
			if id, ok := s.cronIDs[key]; ok {
				next := s.cron.Entry(id).Next.UTC().Format("2006-01-02T15:04:05")
				_, _ = s.db.Exec(`UPDATE schedule_policies SET next_run_at=? WHERE id=?`, next, p.ID)
			}
		}
		rows2.Close()
	}
}

func (s *Server) stopScheduler() {
	if s.cron != nil {
		ctx := s.cron.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func (s *Server) firePolicy(id int64) {
	p, err := s.getPolicy(id)
	if err != nil || !p.Enabled {
		return
	}
	if p.EndDate.Valid && time.Now().UTC().After(p.EndDate.Time) {
		_, _ = s.db.Exec(`UPDATE schedule_policies SET enabled=0,next_run_at=NULL WHERE id=?`, id)
		s.rebuildJobs()
		return
	}
	resources := s.resolvePolicyResources(p)
	if len(resources) == 0 {
		log.Printf("[scheduler] 策略 %s 命中 0 个资源", p.Name)
		return
	}
	taskID, err := s.createTask(p.Action, resources, "schedule:"+p.Name, "schedule", p.ID,
		p.TargetAppID.Int64, p.Ordered)
	if err == nil {
		log.Printf("[scheduler] 策略 %s 触发任务 #%d（%s %d 个资源）", p.Name, taskID, p.Action, len(resources))
	}
}

func (s *Server) resolvePolicyResources(p *SchedulePolicy) []*Resource {
	query := `SELECT ` + resourceCols + ` FROM resources WHERE managed=1 AND deleted_on_cloud=0`
	var args []any
	if p.Scope == "app" && p.TargetAppID.Valid {
		query += ` AND effective_app_id=?`
		args = append(args, p.TargetAppID.Int64)
	} else if p.Scope == "resource" {
		ids := jsonInt64List(p.TargetResourceIDs)
		if len(ids) == 0 {
			return nil
		}
		query += ` AND id IN (`
		for i, id := range ids {
			if i > 0 {
				query += ","
			}
			query += "?"
			n, _ := strconv.ParseInt(id, 10, 64)
			args = append(args, n)
		}
		query += `)`
	} else {
		return nil
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []*Resource{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err == nil {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) runAutoSync() {
	stats := s.syncAll()
	ok := 0
	for _, st := range stats {
		if st.OK {
			ok++
		}
	}
	log.Printf("[scheduler] 自动同步完成：%d/%d 个账号成功", ok, len(stats))
	if n := s.reconcileSessions(); n > 0 {
		log.Printf("[scheduler] 开机会话自动归档 %d 个", n)
	}
}

func (s *Server) loadSyncConfig() syncConfig {
	var raw string
	err := s.db.QueryRow("SELECT value FROM system_settings WHERE `key`='sync_cron'").Scan(&raw)
	if err == nil && raw != "" {
		var cfg syncConfig
		if err := json.Unmarshal([]byte(raw), &cfg); err == nil && len(cfg.Times) > 0 {
			return cfg
		}
	}
	// 回退解析 env：多个 5 段 cron，以 ; 分隔
	parts := strings.Split(strings.ReplaceAll(s.cfg.SyncCron, "\n", ";"), ";")
	cfg := syncConfig{WeekdaysOnly: true}
	seenWeekend := false
	for _, part := range parts {
		f := strings.Fields(strings.TrimSpace(part))
		if len(f) != 5 {
			continue
		}
		var hh, mm int
		if _, err := fmt.Sscanf(f[1], "%d", &hh); err != nil {
			continue
		}
		if _, err := fmt.Sscanf(f[0], "%d", &mm); err != nil {
			continue
		}
		cfg.Times = append(cfg.Times, fmt.Sprintf("%02d:%02d", hh, mm))
		dow := f[4]
		if dow == "*" || strings.Contains(dow, "0") || strings.Contains(dow, "6") || strings.Contains(dow, "7") {
			seenWeekend = true
		}
	}
	if seenWeekend {
		cfg.WeekdaysOnly = false
	}
	if len(cfg.Times) == 0 {
		cfg.Times = []string{"09:00"}
	}
	return cfg
}

func (s *Server) previewNextRuns(times []string, weekdaysOnly bool) []string {
	dow := "1-5"
	if !weekdaysOnly {
		dow = "*"
	}
	out := []string{}
	now := time.Now()
	for _, t := range times {
		var hh, mm int
		if _, err := fmt.Sscanf(t, "%d:%d", &hh, &mm); err != nil {
			continue
		}
		spec := fmt.Sprintf("%d %d * * %s", mm, hh, dow)
		sched, err := cron.ParseStandard(spec)
		if err != nil {
			continue
		}
		next := sched.Next(now)
		out = append(out, next.In(shanghai).Format("2006-01-02 15:04"))
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func (s *Server) triggerPolicyNow(id int64) (int64, error) {
	p, err := s.getPolicy(id)
	if err != nil {
		return 0, err
	}
	resources := s.resolvePolicyResources(p)
	if len(resources) == 0 {
		return 0, fmt.Errorf("策略未匹配到可操作资源")
	}
	return s.createTask(p.Action, resources, "manual:"+p.Name, "schedule", p.ID,
		p.TargetAppID.Int64, p.Ordered)
}

func validateCron(expr, tz string) error {
	if len(strings.Fields(expr)) != 5 {
		return fmt.Errorf("cron 表达式必须为 5 段：分 时 日 月 周")
	}
	if tz != "" && tz != "Asia/Shanghai" {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			return fmt.Errorf("时区非法：%s", tz)
		}
		_ = loc
	}
	if _, err := cron.ParseStandard(expr); err != nil {
		return fmt.Errorf("cron 表达式非法：%v", err)
	}
	return nil
}
