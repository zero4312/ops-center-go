package server

import (
)

type appIn struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Owner   string `json:"owner"`
	Remark  string `json:"remark"`
	Enabled *bool  `json:"enabled"`
}

type appUpdate struct {
	Name    *string `json:"name"`
	Owner   *string `json:"owner"`
	Remark  *string `json:"remark"`
	Enabled *bool   `json:"enabled"`
}

type bindBody struct {
	ResourceIDs []int64 `json:"resource_ids"`
}

func (s *Server) appOut(a *Application) map[string]any {
	stats := map[string]any{"total": 0, "running": 0, "stopped": 0, "other": 0, "types": map[string]int{}}
	rows, err := s.db.Query(`SELECT status,COUNT(*) FROM resources WHERE effective_app_id=? AND deleted_on_cloud=0 GROUP BY status`, a.ID)
	if err == nil {
		for rows.Next() {
			var st string
			var n int
			if rows.Scan(&st, &n) == nil {
				total := stats["total"].(int) + n
				stats["total"] = total
				switch st {
				case "running":
					stats["running"] = stats["running"].(int) + n
				case "stopped":
					stats["stopped"] = stats["stopped"].(int) + n
				default:
					stats["other"] = stats["other"].(int) + n
				}
			}
		}
		rows.Close()
	}
	types := map[string]int{}
	rows2, err := s.db.Query(`SELECT resource_type,COUNT(*) FROM resources WHERE effective_app_id=? AND deleted_on_cloud=0 GROUP BY resource_type`, a.ID)
	if err == nil {
		for rows2.Next() {
			var k string
			var n int
			if rows2.Scan(&k, &n) == nil {
				types[k] = n
			}
		}
		rows2.Close()
	}
	stats["types"] = types
	return map[string]any{
		"id": a.ID, "name": a.Name, "code": a.Code, "owner": a.Owner,
		"remark": a.Remark, "enabled": a.Enabled,
		"created_at": timeValue(a.CreatedAt), "stats": stats,
	}
}

func (s *Server) listApps(c *Context) {
	rows, err := s.db.Query(`SELECT ` + appCols + ` FROM applications ORDER BY name`)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		a, err := scanApp(rows)
		if err == nil {
			items = append(items, s.appOut(a))
		}
	}
	rows.Close()
	// Python 版按资源数降序、名称升序
	sortApps(items)
	c.JSON(200, map[string]any{"items": items, "total": len(items)})
}

func sortApps(items []map[string]any) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0; j-- {
			a, b := items[j-1], items[j]
			sa := a["stats"].(map[string]any)["total"].(int)
			sb := b["stats"].(map[string]any)["total"].(int)
			if sa < sb || (sa == sb && asStr(a["name"]) > asStr(b["name"])) {
				items[j-1], items[j] = items[j], items[j-1]
			} else {
				break
			}
		}
	}
}

func (s *Server) createApp(c *Context) {
	var body appIn
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if body.Name == "" || body.Code == "" {
		fail(c, 400, "应用名称和编码不能为空")
		return
	}
	if countRows(s.db, `SELECT COUNT(*) FROM applications WHERE code=?`, body.Code) > 0 {
		fail(c, 400, "应用编码已存在："+body.Code)
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	res, err := s.db.Exec(`INSERT INTO applications(name,code,owner,remark,enabled,created_at) VALUES(?,?,?,?,?,?)`,
		body.Name, body.Code, body.Owner, body.Remark, enabled, dbNow())
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	s.writeAudit(currentUser(c).Username, "create_app", body.Name, "", clientIP(c), "success")
	c.JSON(201, map[string]any{"id": id, "message": "应用已创建"})
}

func (s *Server) updateApp(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "应用 ID 非法")
		return
	}
	a, err := s.getApp(id)
	if err != nil {
		fail(c, 404, "应用不存在")
		return
	}
	var body appUpdate
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if body.Name != nil {
		a.Name = *body.Name
	}
	if body.Owner != nil {
		a.Owner = *body.Owner
	}
	if body.Remark != nil {
		a.Remark = *body.Remark
	}
	if body.Enabled != nil {
		a.Enabled = *body.Enabled
	}
	_, err = s.db.Exec(`UPDATE applications SET name=?,owner=?,remark=?,enabled=? WHERE id=?`,
		a.Name, a.Owner, a.Remark, a.Enabled, id)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	s.writeAudit(currentUser(c).Username, "update_app", a.Name, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已更新"})
}

func (s *Server) deleteApp(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "应用 ID 非法")
		return
	}
	a, err := s.getApp(id)
	if err != nil {
		fail(c, 404, "应用不存在")
		return
	}
	if !a.Enabled {
		fail(c, 400, "该应用已处于停用状态")
		return
	}
	_, _ = s.db.Exec(`UPDATE resources SET manual_app_id=NULL,effective_app_id=CASE WHEN auto_app_id<>? THEN auto_app_id ELSE NULL END WHERE effective_app_id=?`, id, id)
	_, _ = s.db.Exec(`UPDATE applications SET enabled=0 WHERE id=?`, id)
	s.writeAudit(currentUser(c).Username, "disable_app", a.Name, "停用应用（软删除），资源回退到自动解析归属", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已停用应用 " + a.Name + "（其资源已回退到按实例名自动解析的归属）"})
}

func (s *Server) bindResources(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "应用 ID 非法")
		return
	}
	a, err := s.getApp(id)
	if err != nil {
		fail(c, 404, "应用不存在")
		return
	}
	var body bindBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	n := 0
	for _, rid := range body.ResourceIDs {
		res, err := s.getResource(rid)
		if err != nil {
			continue
		}
		if _, err := s.db.Exec(`UPDATE resources SET manual_app_id=?,effective_app_id=? WHERE id=?`, id, id, res.ID); err == nil {
			n++
		}
	}
	s.writeAudit(currentUser(c).Username, "bind_resources", a.Name, itoa(n)+" 个资源", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已绑定 " + itoa(n) + " 个资源到 " + a.Name})
}

func (s *Server) unbindResources(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "应用 ID 非法")
		return
	}
	var body bindBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	n := 0
	for _, rid := range body.ResourceIDs {
		res, err := s.getResource(rid)
		if err != nil {
			continue
		}
		eff := int64(0)
		if res.AutoAppID.Valid {
			eff = res.AutoAppID.Int64
		}
		_, err = s.db.Exec(`UPDATE resources SET manual_app_id=NULL,effective_app_id=? WHERE id=?`, nullable(eff), res.ID)
		if err == nil {
			n++
		}
	}
	s.writeAudit(currentUser(c).Username, "unbind_resources", "app#"+itoa(int(id)), itoa(n)+" 个资源", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已取消 " + itoa(n) + " 个资源的手工绑定"})
}

func (s *Server) recomputeApps(c *Context) {
	total, changed := s.recomputeAppBinding()
	s.writeAudit(currentUser(c).Username, "recompute_apps", "全部资源",
		"调整 "+itoa(changed)+"/"+itoa(total), clientIP(c), "success")
	c.JSON(200, map[string]any{
		"message": "已重新解析 " + itoa(total) + " 个资源，调整 " + itoa(changed) + " 个",
		"total": total, "changed": changed,
	})
}

func (s *Server) parsePreview(c *Context) {
	var body struct {
		Names []string `json:"names"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	items := []map[string]any{}
	for _, name := range body.Names {
		p := parseResourceName(name)
		items = append(items, map[string]any{
			"name": name, "app_code": p.AppCode, "app_name": p.AppName,
			"env": p.Env, "role": p.Role, "matched": p.Matched,
		})
	}
	c.JSON(200, map[string]any{"items": items})
}
