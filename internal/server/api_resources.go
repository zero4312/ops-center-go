package server

import (
	"fmt"
	"strings"
)

type resourceUpdate struct {
	Managed *bool `json:"managed"`
	AppID   *int64 `json:"app_id"`
	HasApp  bool  `json:"-"`
	Remark  *string `json:"remark"`
}

func (s *Server) resourceOut(r *Resource) map[string]any {
	accountName := nameByID(s.db, "cloud_accounts", nullInt(r.AccountID))
	appName := "未分类"
	if r.ManualAppID.Valid && r.ManualAppID.Int64 != 0 {
		if n := nameByID(s.db, "applications", r.ManualAppID); n != "" {
			appName = n
		}
	} else if r.AutoAppID.Valid && r.AutoAppID.Int64 != 0 {
		if n := nameByID(s.db, "applications", r.AutoAppID); n != "" {
			appName = n
		}
	}
	label := "火山引擎"
	if r.Provider == "alibaba" {
		label = "阿里云"
	}
	chargeLabel := r.ChargeType
	if r.ChargeType == "PostPaid" {
		chargeLabel = "按量"
	} else if r.ChargeType == "PrePaid" {
		chargeLabel = "包年包月"
	}
	appID := any(nil)
	if r.EffectiveAppID.Valid {
		appID = r.EffectiveAppID.Int64
	}
	return map[string]any{
		"id": r.ID, "resource_id": r.ResourceID, "resource_name": r.ResourceName,
		"resource_type": r.ResourceType, "provider": r.Provider, "provider_label": label,
		"region": r.Region, "zone": r.Zone, "status": r.Status, "power_state": r.powerState(),
		"env": r.Env, "spec": r.Spec, "engine_version": r.EngineVersion,
		"cpu": intOrZero(r.CPU), "memory_gb": intOrZero(r.MemoryGB),
		"charge_type": r.ChargeType, "charge_label": chargeLabel,
		"private_ip": r.PrivateIP, "vpc_id": r.VPCID,
		"stop_saving": boolOrNull(r.StopSaving), "stop_saving_reason": r.StopSavingReason,
		"managed": r.Managed, "deleted_on_cloud": r.DeletedOnCloud,
		"released_at": timeValue(r.ReleasedAt), "last_sync_at": timeValue(r.LastSyncAt),
		"account_id": r.AccountID, "account_name": accountName,
		"app_id": appID, "app_name": appName,
		"manual_app_id": intOrZero(r.ManualAppID),
		"is_manual": r.ManualAppID.Valid && r.ManualAppID.Int64 != 0,
	}
}

func (s *Server) listResources(c *Context) {
	where := []string{}
	args := []any{}
	if v := c.Query("app_id"); v != "" {
		where = append(where, "effective_app_id=?")
		n, _ := parseInt(v)
		args = append(args, n)
	}
	if v := c.Query("resource_type"); v != "" {
		where = append(where, "resource_type=?")
		args = append(args, strings.ToUpper(v))
	}
	if v := c.Query("provider"); v != "" {
		where = append(where, "provider=?")
		args = append(args, v)
	}
	if v := c.Query("account_id"); v != "" {
		where = append(where, "account_id=?")
		n, _ := parseInt(v)
		args = append(args, n)
	}
	if v := c.Query("env"); v != "" {
		where = append(where, "env=?")
		args = append(args, v)
	}
	if v := c.Query("managed"); v != "" {
		where = append(where, "managed=?")
		args = append(args, c.QueryBool("managed", true))
	}
	if c.QueryBool("only_deleted", false) {
		where = append(where, "deleted_on_cloud=1")
	} else {
		where = append(where, "deleted_on_cloud=0")
	}
	if kw := c.Query("keyword"); kw != "" {
		where = append(where, "(resource_name LIKE ? OR resource_id LIKE ? OR private_ip LIKE ?)")
		like := "%" + kw + "%"
		args = append(args, like, like, like)
	}
	if ps := c.Query("power_state"); ps != "" {
		switch strings.ToLower(ps) {
		case "running":
			where = append(where, "LOWER(status) IN ('running','starting','pending')")
		case "stopped":
			where = append(where, "LOWER(status) IN ('stopped','stopping','shutdown')")
		case "other":
			where = append(where, "(LOWER(status) NOT IN ('running','starting','pending','stopped','stopping','shutdown') OR status IS NULL OR status='')")
		}
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := c.QueryInt("page_size", 50)
	if pageSize < 1 || pageSize > 500 {
		pageSize = 50
	}
	var total int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM resources`+cond, args...).Scan(&total)
	queryArgs := append([]any{}, args...)
	queryArgs = append(queryArgs, pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(`SELECT `+resourceCols+` FROM resources`+cond+` ORDER BY resource_type,resource_name LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err == nil {
			items = append(items, s.resourceOut(r))
		}
	}
	rows.Close()
	c.JSON(200, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (s *Server) resourceSummary(c *Context) {
	byType := map[string]map[string]int{}
	rows, err := s.db.Query(`SELECT resource_type,status,COUNT(*) FROM resources WHERE deleted_on_cloud=0 GROUP BY resource_type,status`)
	if err == nil {
		for rows.Next() {
			var typ, st string
			var n int
			if rows.Scan(&typ, &st, &n) != nil {
				continue
			}
			if byType[typ] == nil {
				byType[typ] = map[string]int{"total": 0, "running": 0, "stopped": 0, "other": 0}
			}
			d := byType[typ]
			d["total"] += n
			switch st {
			case "running":
				d["running"] += n
			case "stopped":
				d["stopped"] += n
			default:
				d["other"] += n
			}
		}
		rows.Close()
	}
	total := 0
	for _, d := range byType {
		total += d["total"]
	}
	saving := countRows(s.db, `SELECT COUNT(*) FROM resources WHERE deleted_on_cloud=0 AND stop_saving=1`)
	accounts := countRows(s.db, `SELECT COUNT(*) FROM cloud_accounts WHERE enabled=1`)
	apps := countRows(s.db, `SELECT COUNT(*) FROM applications`)
	c.JSON(200, map[string]any{
		"by_type": byType, "stop_saving_count": saving, "account_count": accounts,
		"app_count": apps, "total": total,
	})
}

func (s *Server) listEnvironments(c *Context) {
	rows, err := s.db.Query(`SELECT DISTINCT env FROM resources WHERE deleted_on_cloud=0`)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []string{}
	for rows.Next() {
		var v string
		if rows.Scan(&v) == nil && v != "" {
			items = append(items, v)
		}
	}
	rows.Close()
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j-1] > items[j]; j-- {
			items[j-1], items[j] = items[j], items[j-1]
		}
	}
	c.JSON(200, map[string]any{"items": items})
}

func (s *Server) refreshResourceHandler(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "资源 ID 非法")
		return
	}
	r, err := s.getResource(id)
	if err != nil {
		fail(c, 404, "资源不存在")
		return
	}
	if err := s.refreshResource(r); err != nil {
		fail(c, 400, "刷新失败："+err.Error())
		return
	}
	r, _ = s.getResource(id)
	c.JSON(200, s.resourceOut(r))
}

func (s *Server) refreshManyResources(c *Context) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	query := `SELECT ` + resourceCols + ` FROM resources WHERE deleted_on_cloud=0`
	args := []any{}
	if len(body.IDs) > 0 {
		query += ` AND id IN (`
		for i, id := range body.IDs {
			if i > 0 {
				query += ","
			}
			query += "?"
			args = append(args, id)
		}
		query += `)`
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
	ok, failed := 0, 0
	for _, r := range resources {
		if err := s.refreshResource(r); err == nil {
			ok++
		} else {
			failed++
		}
	}
	c.JSON(200, map[string]any{"succeed": ok, "failed": failed, "total": len(resources)})
}

func (s *Server) updateResource(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "资源 ID 非法")
		return
	}
	r, err := s.getResource(id)
	if err != nil {
		fail(c, 404, "资源不存在")
		return
	}
	var raw map[string]any
	if err := c.ShouldBindJSON(&raw); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	managed := r.Managed
	if v, ok := raw["managed"]; ok {
		if b, ok := v.(bool); ok {
			managed = b
		}
	}
	manual := r.ManualAppID.Int64
	eff := r.EffectiveAppID.Int64
	if v, ok := raw["app_id"]; ok {
		if v == nil {
			manual, eff = 0, r.AutoAppID.Int64
		} else {
			appID := toInt64(v)
			if countRows(s.db, `SELECT COUNT(*) FROM applications WHERE id=?`, appID) == 0 {
				fail(c, 404, "应用不存在")
				return
			}
			manual, eff = appID, appID
		}
	}
	_, err = s.db.Exec(`UPDATE resources SET managed=?,manual_app_id=?,effective_app_id=? WHERE id=?`,
		managed, nullable(manual), nullable(eff), id)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	s.writeAudit(currentUser(c).Username, "update_resource", r.ResourceName, marshalJSON(raw), clientIP(c), "success")
	r, _ = s.getResource(id)
	c.JSON(200, s.resourceOut(r))
}

func (s *Server) batchAssign(c *Context) {
	var body struct {
		ResourceIDs []int64 `json:"resource_ids"`
		AppID       *int64  `json:"app_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if len(body.ResourceIDs) == 0 {
		fail(c, 400, "resource_ids 不能为空")
		return
	}
	appName := "(自动解析)"
	if body.AppID != nil && *body.AppID != 0 {
		a, err := s.getApp(*body.AppID)
		if err != nil {
			fail(c, 404, "应用不存在")
			return
		}
		appName = a.Name
	}
	n := 0
	for _, id := range body.ResourceIDs {
		r, err := s.getResource(id)
		if err != nil {
			continue
		}
		manual, eff := int64(0), r.AutoAppID.Int64
		if body.AppID != nil && *body.AppID != 0 {
			manual, eff = *body.AppID, *body.AppID
		}
		if _, err := s.db.Exec(`UPDATE resources SET manual_app_id=?,effective_app_id=? WHERE id=?`,
			nullable(manual), nullable(eff), id); err == nil {
			n++
		}
	}
	action := "恢复自动解析"
	if body.AppID != nil && *body.AppID != 0 {
		action = "绑定到 " + appName
	}
	s.writeAudit(currentUser(c).Username, "batch_assign", appName, fmt.Sprintf("%d 个资源%s", n, action), clientIP(c), "success")
	c.JSON(200, map[string]any{"message": fmt.Sprintf("已将 %d 个资源%s", n, action), "count": n})
}
