package server

import (
	"fmt"
	"log"
	"sort"
	"sync"
	"time"
)

var rdsLock sync.Mutex

func taskOrder(action, rtype string) int {
	switch action + ":" + rtype {
	case "start: RDS":
		return 10
	case "start: ECS":
		return 20
	case "stop: ECS":
		return 10
	case "stop: RDS":
		return 20
	}
	return 99
}

func targetStatus(action string) string {
	if action == "start" {
		return "running"
	}
	return "stopped"
}

func (s *Server) createTask(action string, resources []*Resource, operator, trigger string,
	policyID, targetAppID int64, ordered bool) (int64, error) {
	scope := "custom"
	if targetAppID != 0 {
		scope = "app"
	}
	res, err := s.db.Exec("INSERT INTO operation_tasks(action,scope,target_app_id,`trigger`,policy_id,operator,status,total,succeed,failed,skipped,created_at) VALUES(?,?,?,?,?,?,'pending',?,0,0,0,?)",
		action, scope, nullable(targetAppID), trigger, nullable(policyID), operator, len(resources), dbNow())
	if err != nil {
		return 0, err
	}
	taskID, _ := res.LastInsertId()
	for _, r := range resources {
		accName := nameByID(s.db, "cloud_accounts", nullInt(r.AccountID))
		_, err = s.db.Exec(`INSERT INTO task_items(task_id,resource_id,cloud_resource_id,resource_name,resource_type,account_name,status,message,request_id,started_at,finished_at) VALUES(?,?,?,?,?,?,'pending','','',NULL,NULL)`,
			taskID, r.ID, r.ResourceID, r.ResourceName, r.ResourceType, accName)
		if err != nil {
			return taskID, err
		}
	}
	go s.runTask(taskID, ordered)
	return taskID, nil
}

type itemJob struct {
	id   int64
	kind string
}

func (s *Server) runTask(taskID int64, ordered bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[executor] 任务 %d 异常: %v", taskID, r)
		}
	}()
	task, err := s.getTask(taskID)
	if err != nil || task == nil {
		return
	}
	_, _ = s.db.Exec(`UPDATE operation_tasks SET status='running',started_at=? WHERE id=?`, dbNow(), taskID)

	rows, err := s.db.Query(`SELECT `+itemCols+` FROM task_items WHERE task_id=? ORDER BY id`, taskID)
	if err != nil {
		return
	}
	jobs := []itemJob{}
	byID := map[int64]string{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err == nil {
			jobs = append(jobs, itemJob{it.ID, it.ResourceType})
			byID[it.ID] = it.ResourceType
		}
	}
	rows.Close()
	if ordered {
		sort.SliceStable(jobs, func(i, j int) bool {
			return taskOrder(task.Action, byID[jobs[i].id]) < taskOrder(task.Action, byID[jobs[j].id])
		})
	}

	workers := s.cfg.MaxWorkers
	if workers < 1 {
		workers = 1
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}
	ch := make(chan itemJob, len(jobs))
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				s.runItem(task.Action, j.id)
			}
		}()
	}
	wg.Wait()

	var succeed, failed, skipped int
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(status='success'),0),COALESCE(SUM(status='failed'),0),COALESCE(SUM(status='skipped'),0) FROM task_items WHERE task_id=?`, taskID).
		Scan(&succeed, &failed, &skipped)
	status := "success"
	if failed > 0 && succeed > 0 {
		status = "partial"
	} else if failed > 0 {
		status = "failed"
	}
	_, _ = s.db.Exec(`UPDATE operation_tasks SET status=?,succeed=?,failed=?,skipped=?,finished_at=? WHERE id=?`,
		status, succeed, failed, skipped, dbNow(), taskID)

	s.refreshStatusForTask(taskID)

	if task.Trigger == "schedule" && task.PolicyID.Valid {
		s.writeScheduleLog(taskID)
	}
}

func (s *Server) runItem(action string, itemID int64) {
	item, err := scanItem(s.db.QueryRow(`SELECT `+itemCols+` FROM task_items WHERE id=?`, itemID))
	if err != nil {
		return
	}
	setItem := func(status, msg, requestID string, started bool) {
		if started {
			_, _ = s.db.Exec(`UPDATE task_items SET status=?,message=?,request_id=?,started_at=?,finished_at=? WHERE id=?`,
				status, msg, requestID, dbNow(), dbNow(), itemID)
		} else {
			_, _ = s.db.Exec(`UPDATE task_items SET status=?,message=?,request_id=?,finished_at=? WHERE id=?`,
				status, msg, requestID, dbNow(), itemID)
		}
	}
	if !item.ResourceID.Valid {
		setItem("failed", "资源记录不存在，可能已被删除", "", false)
		return
	}
	r, err := s.getResource(item.ResourceID.Int64)
	if err != nil {
		setItem("failed", "资源记录不存在，可能已被删除", "", false)
		return
	}
	if !r.Managed {
		setItem("skipped", "已排除纳管", "", false)
		return
	}
	if r.DeletedOnCloud {
		setItem("skipped", "云上已释放", "", false)
		return
	}
	if r.powerState() == targetStatus(action) {
		setItem("skipped", "已处于目标状态", "", false)
		return
	}
	a, err := s.getAccount(r.AccountID)
	if err != nil || !a.Enabled {
		setItem("failed", "云账号不存在或已停用", "", false)
		return
	}
	p, err := s.providerFor(a)
	if err != nil {
		setItem("failed", humanError(err), "", false)
		return
	}
	_, _ = s.db.Exec(`UPDATE task_items SET status='running',started_at=? WHERE id=?`, dbNow(), itemID)

	var requestID string
	invoke := func() error {
		isRDS := r.ResourceType == "RDS"
		switch {
		case isRDS && action == "start":
			requestID, err = p.StartRDS(r.ResourceID)
		case isRDS:
			requestID, err = p.StopRDS(r.ResourceID)
		case action == "start":
			requestID, err = p.StartECS(r.ResourceID)
		default:
			requestID, err = p.StopECS(r.ResourceID, "StopCharging")
		}
		return err
	}
	if r.ResourceType == "RDS" {
		rdsLock.Lock()
		err = invoke()
		rdsLock.Unlock()
	} else {
		err = invoke()
	}
	if err != nil {
		setItem("failed", humanError(err), "", true)
	} else {
		setItem("success", "指令已下发", requestID, true)
	}
}

func (s *Server) refreshStatusForTask(taskID int64) {
	task, err := s.getTask(taskID)
	if err != nil {
		return
	}
	want := targetStatus(task.Action)
	rows, err := s.db.Query(`SELECT resource_id FROM task_items WHERE task_id=? AND status='success' AND resource_id IS NOT NULL`, taskID)
	if err != nil {
		return
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return
	}
	interval := s.cfg.PollInterval
	if interval < 5 {
		interval = 5
	}
	deadline := time.Now().Add(time.Duration(s.cfg.OpTimeout) * time.Second)
	for len(ids) > 0 && time.Now().Before(deadline) {
		groups := map[int64]map[string][]int64{}
		for _, id := range ids {
			r, err := s.getResource(id)
			if err != nil {
				continue
			}
			if groups[r.AccountID] == nil {
				groups[r.AccountID] = map[string][]int64{}
			}
			groups[r.AccountID][r.ResourceType] = append(groups[r.AccountID][r.ResourceType], r.ID)
		}
		pending := []int64{}
		for accountID, byType := range groups {
			a, err := s.getAccount(accountID)
			if err != nil || !a.Enabled {
				for _, list := range byType {
					pending = append(pending, list...)
				}
				continue
			}
			p, err := s.providerFor(a)
			if err != nil {
				continue
			}
			for rtype, list := range byType {
				var cloud []CloudResource
				if rtype == "ECS" {
					cloud, err = p.ListECS()
				} else {
					cloud, err = p.ListRDS()
				}
				if err != nil {
					pending = append(pending, list...)
					continue
				}
				statusMap := map[string]string{}
				for _, c := range cloud {
					statusMap[c.ResourceID] = c.Status
				}
				for _, id := range list {
					r, err := s.getResource(id)
					if err != nil {
						continue
					}
					st, ok := statusMap[r.ResourceID]
					if !ok {
						_, _ = s.db.Exec(`UPDATE resources SET deleted_on_cloud=1,released_at=?,last_sync_at=? WHERE id=?`,
							dbNow(), dbNow(), id)
						continue
					}
					_, _ = s.db.Exec(`UPDATE resources SET status=?,last_sync_at=? WHERE id=?`, st, dbNow(), id)
					if st != want {
						pending = append(pending, id)
					}
				}
			}
		}
		ids = pending
		if len(ids) == 0 || !time.Now().Before(deadline) {
			break
		}
		time.Sleep(time.Duration(interval) * time.Second)
	}
	if len(ids) > 0 {
		log.Printf("[executor] 任务 %d 状态回刷超时，仍有 %d 个未落定", taskID, len(ids))
	}
}

func (s *Server) refreshResource(r *Resource) error {
	a, err := s.getAccount(r.AccountID)
	if err != nil {
		return err
	}
	p, err := s.providerFor(a)
	if err != nil {
		return err
	}
	var cloud []CloudResource
	if r.ResourceType == "ECS" {
		cloud, err = p.ListECS()
	} else {
		cloud, err = p.ListRDS()
	}
	if err != nil {
		return err
	}
	for _, c := range cloud {
		if c.ResourceID == r.ResourceID {
			_, err = s.db.Exec(`UPDATE resources SET status=?,charge_type=?,spec=?,engine_version=?,cpu=?,memory_gb=?,last_sync_at=? WHERE id=?`,
				c.Status, firstString(c.ChargeType, r.ChargeType), firstString(c.Spec, r.Spec),
				firstString(c.EngineVersion, r.EngineVersion), nullable(c.CPU.Int64), nullable(c.MemoryGB.Int64),
				dbNow(), r.ID)
			return err
		}
	}
	if r.Managed {
		_, _ = s.db.Exec(`UPDATE resources SET deleted_on_cloud=1,released_at=?,last_sync_at=? WHERE id=?`,
			dbNow(), dbNow(), r.ID)
	} else {
		_, _ = s.db.Exec(`UPDATE resources SET last_sync_at=? WHERE id=?`, dbNow(), r.ID)
	}
	return fmt.Errorf("云上未找到该实例")
}

func (s *Server) writeScheduleLog(taskID int64) {
	task, err := s.getTask(taskID)
	if err != nil {
		return
	}
	var policyName string
	if task.PolicyID.Valid {
		_ = s.db.QueryRow(`SELECT name FROM schedule_policies WHERE id=?`, task.PolicyID.Int64).Scan(&policyName)
	} else {
		policyName = "(已删除策略)"
	}
	if policyName == "" {
		policyName = "(已删除策略)"
	}
	_, _ = s.db.Exec(`INSERT INTO schedule_logs(policy_id,policy_name,task_id,fired_at,status,total,succeed,failed,skipped,message) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		nullable(task.PolicyID.Int64), policyName, taskID, dbNow(), task.Status, task.Total,
		task.Succeed, task.Failed, task.Skipped, "")
	if task.PolicyID.Valid {
		_, _ = s.db.Exec(`UPDATE schedule_policies SET last_run_at=?,last_status=?,last_task_id=? WHERE id=?`,
			dbNow(), task.Status, taskID, task.PolicyID.Int64)
	}
}

func (s *Server) reconcileSessions() int {
	rows, err := s.db.Query(`SELECT ` + taskCols + ` FROM operation_tasks WHERE action='start' AND closed_at IS NULL`)
	if err != nil {
		return 0
	}
	tasks := []*OperationTask{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err == nil {
			tasks = append(tasks, t)
		}
	}
	rows.Close()
	moved := 0
	for _, t := range tasks {
		itemRows, err := s.db.Query(`SELECT resource_id FROM task_items WHERE task_id=? AND resource_id IS NOT NULL`, t.ID)
		if err != nil {
			continue
		}
		ids := []int64{}
		for itemRows.Next() {
			var id int64
			if itemRows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		itemRows.Close()
		if len(ids) == 0 {
			continue
		}
		allDown := true
		for _, id := range ids {
			r, err := s.getResource(id)
			if err != nil || (!r.DeletedOnCloud && r.Status != "stopped") {
				allDown = false
				break
			}
		}
		if allDown {
			now := dbNow()
			res, err := s.db.Exec("INSERT INTO operation_tasks(action,scope,target_app_id,`trigger`,policy_id,operator,status,total,succeed,failed,skipped,started_at,finished_at,created_at) VALUES('stop',?,?,'auto',NULL,'system(sync-reconcile)','success',?,?,0,0,?,?,?)",
				t.Scope, nullable(t.TargetAppID.Int64), len(ids), len(ids), now, now, now)
			if err != nil {
				continue
			}
			stopID, _ := res.LastInsertId()
			for _, id := range ids {
				r, err := s.getResource(id)
				if err != nil {
					continue
				}
				_, _ = s.db.Exec(`INSERT INTO task_items(task_id,resource_id,cloud_resource_id,resource_name,resource_type,account_name,status,message,request_id,started_at,finished_at) VALUES(?,?,?,?,?,?,'skipped','云上已处于关机状态，由每日同步自动归档','',NULL,?)`,
					stopID, r.ID, r.ResourceID, r.ResourceName, r.ResourceType,
					nameByID(s.db, "cloud_accounts", nullInt(r.AccountID)), now)
			}
			_, _ = s.db.Exec(`UPDATE operation_tasks SET closed_at=?,close_task_id=? WHERE id=?`, now, stopID, t.ID)
			s.writeAudit("system(sync-reconcile)", "stop",
				fmt.Sprintf("开机会话#%d", t.ID),
				fmt.Sprintf("每日同步检测到实例已全部停机，自动归档开机会话#%d（共 %d 个实例）", t.ID, len(ids)), "", "success")
			moved++
		}
	}
	return moved
}
