package server

import (
	"fmt"
	"strings"
)

type operateBody struct {
	Action       string  `json:"action"`
	AppID        *int64  `json:"app_id"`
	ResourceIDs  []int64 `json:"resource_ids"`
	ResourceType string  `json:"resource_type"`
	Ordered      *bool   `json:"ordered"`
}

func (s *Server) taskItems(taskID int64) []*TaskItem {
	rows, err := s.db.Query(`SELECT `+itemCols+` FROM task_items WHERE task_id=? ORDER BY id`, taskID)
	if err != nil {
		return []*TaskItem{}
	}
	out := []*TaskItem{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err == nil {
			out = append(out, it)
		}
	}
	rows.Close()
	return out
}

func (s *Server) taskOut(t *OperationTask, withItems bool) map[string]any {
	items := s.taskItems(t.ID)
	targets := []map[string]any{}
	names := []string{}
	for _, it := range items {
		targets = append(targets, map[string]any{
			"name": it.ResourceName, "type": it.ResourceType, "account": it.AccountName,
		})
		if it.ResourceName != "" {
			names = append(names, it.ResourceName)
		}
	}
	succeed, failed, skipped := 0, 0, 0
	for _, it := range items {
		switch it.Status {
		case "success":
			succeed++
		case "failed":
			failed++
		case "skipped":
			skipped++
		}
	}
	status := t.Status
	if status == "success" || status == "partial" || status == "failed" {
		if failed == 0 && succeed > 0 {
			status = "success"
		} else if succeed > 0 {
			status = "partial"
		} else if failed == 0 {
			status = "success"
		} else {
			status = "failed"
		}
	}
	sessionStatus := "running"
	if t.ClosedAt.Valid {
		sessionStatus = "closed"
	}
	policyName := ""
	if t.PolicyID.Valid {
		policyName = nameByID(s.db, "schedule_policies", t.PolicyID)
	}
	label := "节省关机"
	if t.Action == "start" {
		label = "开机"
	}
	data := map[string]any{
		"id": t.ID, "action": t.Action, "action_label": label,
		"scope": t.Scope, "trigger": t.Trigger, "operator": t.Operator,
		"status": status, "session_status": sessionStatus,
		"total": t.Total, "succeed": succeed, "failed": failed, "skipped": skipped,
		"started_at": timeValue(t.StartedAt), "finished_at": timeValue(t.FinishedAt),
		"created_at": timeValue(t.CreatedAt), "closed_at": timeValue(t.ClosedAt),
		"close_task_id": intOrZero(t.CloseTaskID), "policy_id": intOrZero(t.PolicyID),
		"policy_name": policyName, "target_instances": targets,
		"instance_names": strings.Join(names, ", "),
	}
	if t.TargetAppID.Valid {
		data["app_name"] = nameByID(s.db, "applications", t.TargetAppID)
	}
	if withItems {
		itemOut := []map[string]any{}
		for _, it := range items {
			itemOut = append(itemOut, map[string]any{
				"id": it.ID, "resource_name": it.ResourceName,
				"cloud_resource_id": it.CloudResourceID, "resource_type": it.ResourceType,
				"account_name": it.AccountName, "status": it.Status, "message": it.Message,
				"request_id": it.RequestID, "started_at": timeValue(it.StartedAt),
				"finished_at": timeValue(it.FinishedAt),
			})
		}
		data["items"] = itemOut
		if t.CloseTaskID.Valid {
			ct, err := s.getTask(t.CloseTaskID.Int64)
			if err == nil {
				closeItems := []map[string]any{}
				for _, ci := range s.taskItems(ct.ID) {
					closeItems = append(closeItems, map[string]any{
						"resource_name": ci.ResourceName, "resource_type": ci.ResourceType,
						"account_name": ci.AccountName, "status": ci.Status, "message": ci.Message,
					})
				}
				data["close_task"] = map[string]any{
					"id": ct.ID, "status": ct.Status, "total": ct.Total,
					"succeed": ct.Succeed, "failed": ct.Failed, "skipped": ct.Skipped,
					"items": closeItems,
				}
			}
		}
	}
	return data
}

func (s *Server) listTasks(c *Context) {
	where := []string{}
	args := []any{}
	if v := c.Query("action"); v != "" {
		where = append(where, "action=?")
		args = append(args, v)
	}
	if v := c.Query("policy_id"); v != "" {
		where = append(where, "policy_id=?")
		n, _ := parseInt(v)
		args = append(args, n)
	}
	if v := c.Query("trigger"); v != "" {
		where = append(where, "`trigger`=?")
		args = append(args, v)
	}
	switch c.Query("state") {
	case "running":
		where = append(where, "closed_at IS NULL")
	case "archived":
		where = append(where, "closed_at IS NOT NULL")
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := c.QueryInt("page_size", 20)
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	var total int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM operation_tasks`+cond, args...).Scan(&total)
	queryArgs := append([]any{}, args...)
	queryArgs = append(queryArgs, pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(`SELECT `+taskCols+` FROM operation_tasks`+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err == nil {
			items = append(items, s.taskOut(t, false))
		}
	}
	rows.Close()
	c.JSON(200, map[string]any{"total": total, "page": page, "page_size": pageSize, "items": items})
}

func (s *Server) runningTasks(c *Context) {
	rows, err := s.db.Query(`SELECT ` + taskCols + ` FROM operation_tasks WHERE status IN ('pending','running') ORDER BY id DESC`)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err == nil {
			items = append(items, s.taskOut(t, false))
		}
	}
	rows.Close()
	c.JSON(200, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) taskStats(c *Context) {
	rows, err := s.db.Query(`SELECT status,COUNT(*) FROM operation_tasks GROUP BY status`)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if rows.Scan(&k, &n) == nil {
			items[k] = n
		}
	}
	rows.Close()
	c.JSON(200, map[string]any{"items": items})
}

func (s *Server) getTaskHandler(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "任务 ID 非法")
		return
	}
	t, err := s.getTask(id)
	if err != nil {
		fail(c, 404, "任务不存在")
		return
	}
	c.JSON(200, s.taskOut(t, true))
}

func (s *Server) executeOperation(c *Context) {
	var body operateBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if body.Action != "start" && body.Action != "stop" {
		fail(c, 400, "action 只能是 start 或 stop")
		return
	}
	query := `SELECT ` + resourceCols + ` FROM resources WHERE deleted_on_cloud=0`
	appID := int64(0)
	if body.AppID != nil {
		appID = *body.AppID
	}
	if appID != 0 {
		if _, err := s.getApp(appID); err != nil {
			fail(c, 404, "应用不存在")
			return
		}
		query += ` AND effective_app_id=? AND managed=1`
		body.ResourceIDs = []int64{appID} // 占位，查询参数在下方覆盖
	} else if len(body.ResourceIDs) > 0 {
		query += ` AND id IN (`
		for i := range body.ResourceIDs {
			if i > 0 {
				query += ","
			}
			query += "?"
		}
		query += `)`
	} else {
		fail(c, 400, "必须指定 app_id 或 resource_ids")
		return
	}
	if body.ResourceType != "" {
		query += ` AND resource_type=?`
	}
	args := []any{}
	if appID != 0 {
		args = append(args, appID)
	} else {
		for _, id := range body.ResourceIDs {
			args = append(args, id)
		}
	}
	if body.ResourceType != "" {
		args = append(args, strings.ToUpper(body.ResourceType))
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	resources := []*Resource{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err == nil {
			resources = append(resources, r)
		}
	}
	rows.Close()
	if len(resources) == 0 {
		fail(c, 400, "没有匹配到可操作的资源")
		return
	}
	ordered := true
	if body.Ordered != nil {
		ordered = *body.Ordered
	}
	taskID, err := s.createTask(body.Action, resources, currentUser(c).Username, "manual", 0, appID, ordered)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	label := "开机"
	if body.Action == "stop" {
		label = "节省关机"
	}
	names := []string{}
	full := []string{}
	for _, r := range resources {
		if r.ResourceName != "" {
			names = append(names, r.ResourceName)
			full = append(full, fmt.Sprintf("%s(%s)", r.ResourceName, r.ResourceType))
		}
	}
	target := strings.Join(names, "、")
	if len([]rune(target)) > 230 {
		target = string([]rune(target)[:230]) + fmt.Sprintf("…（共 %d 个实例）", len(resources))
	}
	if target == "" {
		if appID != 0 {
			target = "应用#" + itoa(int(appID))
		} else {
			target = fmt.Sprintf("%d 个资源", len(resources))
		}
	}
	detail := fmt.Sprintf("%s %d 个资源：%s", label, len(resources), strings.Join(full, "；"))
	s.writeAudit(currentUser(c).Username, body.Action, target, detail, clientIP(c), "success")
	c.JSON(200, map[string]any{
		"task_id": taskID, "total": len(resources),
		"message": fmt.Sprintf("%s指令已下发，共 %d 个资源", label, len(resources)),
	})
}

func (s *Server) closeTask(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "任务 ID 非法")
		return
	}
	t, err := s.getTask(id)
	if err != nil {
		fail(c, 404, "任务不存在")
		return
	}
	if t.Action != "start" {
		fail(c, 400, "只能对开机任务执行一键关机")
		return
	}
	if t.ClosedAt.Valid {
		fail(c, 400, "该开机会话已关机归档")
		return
	}
	itemIDs := []int64{}
	rows, err := s.db.Query(`SELECT resource_id FROM task_items WHERE task_id=? AND resource_id IS NOT NULL`, id)
	if err == nil {
		for rows.Next() {
			var rid int64
			if rows.Scan(&rid) == nil {
				itemIDs = append(itemIDs, rid)
			}
		}
		rows.Close()
	}
	resources := []*Resource{}
	for _, rid := range itemIDs {
		r, err := s.getResource(rid)
		if err == nil {
			resources = append(resources, r)
		}
	}
	if len(resources) == 0 {
		fail(c, 400, "该开机会话下无可用资源（可能已被删除），无法关机")
		return
	}
	stopID, err := s.createTask("stop", resources, fmt.Sprintf("close:#%d", id), "manual", 0, t.TargetAppID.Int64, true)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	now := dbNow()
	_, _ = s.db.Exec(`UPDATE operation_tasks SET closed_at=?,close_task_id=? WHERE id=?`, now, stopID, id)
	s.writeAudit(currentUser(c).Username, "close", fmt.Sprintf("开机会话#%d", id),
		fmt.Sprintf("对 %d 个实例发起节省停机（关机任务#%d）", len(resources), stopID), clientIP(c), "success")
	c.JSON(200, map[string]any{
		"message": "已发起一键关机", "close_task_id": stopID,
		"closed_at": now.UTC().Format("2006-01-02T15:04:05"),
	})
}
