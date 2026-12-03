package server

import (
)

type accountIn struct {
	Name       string   `json:"name"`
	Provider   string   `json:"provider"`
	Region     string   `json:"region"`
	AccessKeyID string  `json:"access_key_id"`
	Secret     string   `json:"access_key_secret"`
	VPCIDs     []string `json:"vpc_ids"`
	Remark     string   `json:"remark"`
	Enabled    *bool    `json:"enabled"`
}

type accountUpdate struct {
	Name       *string  `json:"name"`
	Region     *string  `json:"region"`
	AccessKeyID *string `json:"access_key_id"`
	Secret     *string  `json:"access_key_secret"`
	VPCIDs     *[]string `json:"vpc_ids"`
	Remark     *string  `json:"remark"`
	Enabled    *bool    `json:"enabled"`
}

func (s *Server) accountOut(a *CloudAccount) map[string]any {
	counts := map[string]int{}
	rows, err := s.db.Query(`SELECT resource_type,COUNT(*) FROM resources WHERE account_id=? AND deleted_on_cloud=0 GROUP BY resource_type`, a.ID)
	if err == nil {
		for rows.Next() {
			var k string
			var n int
			if rows.Scan(&k, &n) == nil {
				counts[k] = n
			}
		}
		rows.Close()
	}
	label := "火山引擎"
	if a.Provider == "alibaba" {
		label = "阿里云"
	}
	return map[string]any{
		"id": a.ID, "name": a.Name, "provider": a.Provider, "provider_label": label,
		"region": a.Region, "access_key_id": a.AccessKeyID,
		"access_key_secret_masked": maskSecret(s.crypt.decrypt(a.AccessKeySecretEnc), 4),
		"vpc_ids": jsonMap(a.VPCIDsJSON), "remark": a.Remark, "enabled": a.Enabled,
		"last_check_at": timeValue(a.LastCheckAt), "last_check_ok": boolOrNull(a.LastCheckOK),
		"last_check_msg": a.LastCheckMsg, "last_sync_at": timeValue(a.LastSyncAt),
		"last_sync_msg": a.LastSyncMsg, "created_at": timeValue(a.CreatedAt),
		"resource_counts": counts,
	}
}

func (s *Server) listAccounts(c *Context) {
	rows, err := s.db.Query(`SELECT ` + accountCols + ` FROM cloud_accounts ORDER BY id`)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err == nil {
			items = append(items, s.accountOut(a))
		}
	}
	rows.Close()
	c.JSON(200, map[string]any{
		"items": items,
		"providers": []map[string]string{
			{"value": "alibaba", "label": "阿里云"},
			{"value": "volcengine", "label": "火山引擎"},
		},
	})
}

func (s *Server) createAccount(c *Context) {
	var body accountIn
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if body.Name == "" || body.Region == "" || body.AccessKeyID == "" || body.Secret == "" {
		fail(c, 400, "必填字段不能为空")
		return
	}
	if body.Provider != "alibaba" && body.Provider != "volcengine" {
		fail(c, 400, "不支持的云厂商："+body.Provider)
		return
	}
	if countRows(s.db, `SELECT COUNT(*) FROM cloud_accounts WHERE name=?`, body.Name) > 0 {
		fail(c, 400, "账号名称已存在："+body.Name)
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	if body.VPCIDs == nil {
		body.VPCIDs = []string{}
	}
	res, err := s.db.Exec(`INSERT INTO cloud_accounts(name,provider,region,access_key_id,access_key_secret_enc,vpc_ids,remark,enabled,last_check_msg,last_sync_msg,created_at) VALUES(?,?,?,?,?,?,?,?,'','',?)`,
		body.Name, body.Provider, body.Region, body.AccessKeyID, s.crypt.encrypt(body.Secret),
		marshalJSON(body.VPCIDs), body.Remark, enabled, dbNow())
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	s.writeAudit(currentUser(c).Username, "create_account", body.Name, body.Provider+"/"+body.Region, clientIP(c), "success")
	c.JSON(201, map[string]any{"id": id, "message": "云账号已添加，建议立即执行连接测试"})
}

func (s *Server) updateAccount(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "账号 ID 非法")
		return
	}
	a, err := s.getAccount(id)
	if err != nil {
		fail(c, 404, "云账号不存在")
		return
	}
	var body accountUpdate
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if body.Name != nil {
		a.Name = *body.Name
	}
	if body.Region != nil {
		a.Region = *body.Region
	}
	if body.AccessKeyID != nil {
		a.AccessKeyID = *body.AccessKeyID
	}
	if body.Remark != nil {
		a.Remark = *body.Remark
	}
	if body.Enabled != nil {
		a.Enabled = *body.Enabled
	}
	secret := a.AccessKeySecretEnc
	if body.Secret != nil && *body.Secret != "" {
		secret = s.crypt.encrypt(*body.Secret)
	}
	vpc := marshalJSON(jsonMap(a.VPCIDsJSON))
	if body.VPCIDs != nil {
		vpc = marshalJSON(*body.VPCIDs)
	}
	_, err = s.db.Exec(`UPDATE cloud_accounts SET name=?,region=?,access_key_id=?,access_key_secret_enc=?,vpc_ids=?,remark=?,enabled=? WHERE id=?`,
		a.Name, a.Region, a.AccessKeyID, secret, vpc, a.Remark, a.Enabled, id)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	s.writeAudit(currentUser(c).Username, "update_account", a.Name, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已更新"})
}

func (s *Server) deleteAccount(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "账号 ID 非法")
		return
	}
	a, err := s.getAccount(id)
	if err != nil {
		fail(c, 404, "云账号不存在")
		return
	}
	// 手工级联删除资源与任务明细引用，避免外键约束失败
	_, _ = s.db.Exec(`DELETE FROM task_items WHERE resource_id IN (SELECT id FROM resources WHERE account_id=?)`, id)
	_, _ = s.db.Exec(`DELETE FROM resources WHERE account_id=?`, id)
	if _, err := s.db.Exec(`DELETE FROM cloud_accounts WHERE id=?`, id); err != nil {
		fail(c, 500, err.Error())
		return
	}
	s.writeAudit(currentUser(c).Username, "delete_account", a.Name, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已删除云账号 " + a.Name + " 及其资源记录"})
}

func (s *Server) testAccount(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "账号 ID 非法")
		return
	}
	a, err := s.getAccount(id)
	if err != nil {
		fail(c, 404, "云账号不存在")
		return
	}
	p, err := s.providerFor(a)
	ok, msg := false, ""
	if err != nil {
		msg = err.Error()
	} else {
		ok, msg = p.TestConnection()
	}
	_, _ = s.db.Exec(`UPDATE cloud_accounts SET last_check_at=?,last_check_ok=?,last_check_msg=? WHERE id=?`,
		dbNow(), ok, msg, id)
	c.JSON(200, map[string]any{"ok": ok, "message": msg})
}

func (s *Server) syncOneAccount(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "账号 ID 非法")
		return
	}
	a, err := s.getAccount(id)
	if err != nil {
		fail(c, 404, "云账号不存在")
		return
	}
	stat := s.syncAccount(a)
	result := "success"
	if !stat.OK {
		result = "failed"
	}
	s.writeAudit(currentUser(c).Username, "sync_resources", a.Name, stat.Message, clientIP(c), result)
	c.JSON(200, stat)
}

func (s *Server) syncAllAccounts(c *Context) {
	stats := s.syncAll()
	ok := 0
	for _, st := range stats {
		if st.OK {
			ok++
		}
	}
	result := "success"
	if ok != len(stats) {
		result = "partial"
	}
	s.writeAudit(currentUser(c).Username, "sync_all", itoa(len(stats))+" 个账号", "成功 "+itoa(ok), clientIP(c), result)
	c.JSON(200, map[string]any{"items": stats, "total": len(stats), "succeed": ok})
}
