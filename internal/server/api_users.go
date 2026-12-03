package server

import (
	"strings"
)

var roleLabels = map[string]string{"admin": "管理员", "operator": "运维", "readonly": "只读"}

type userIn struct {
	Username string `json:"username"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	Email    string `json:"email"`
	Enabled  *bool  `json:"enabled"`
}

func (s *Server) userOut(u *User) map[string]any {
	label := roleLabels[u.Role]
	if label == "" {
		label = u.Role
	}
	return map[string]any{
		"id": u.ID, "username": u.Username, "full_name": u.FullName,
		"role": u.Role, "role_label": label, "email": u.Email,
		"enabled": u.Enabled, "last_login_at": timeValue(u.LastLoginAt),
		"created_at": timeValue(u.CreatedAt),
	}
}

func (s *Server) listUsers(c *Context) {
	rows, err := s.db.Query(`SELECT ` + userCols + ` FROM users ORDER BY id`)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err == nil {
			items = append(items, s.userOut(u))
		}
	}
	rows.Close()
	roles := []map[string]string{
		{"value": "admin", "label": "管理员"},
		{"value": "operator", "label": "运维"},
		{"value": "readonly", "label": "只读"},
	}
	c.JSON(200, map[string]any{"items": items, "roles": roles})
}

func (s *Server) createUser(c *Context) {
	var body userIn
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if len(body.Username) < 3 || len(body.Password) < 8 {
		fail(c, 400, "用户名至少 3 位，密码至少 8 位")
		return
	}
	if _, ok := roleLabels[body.Role]; !ok {
		fail(c, 400, "角色非法")
		return
	}
	if countRows(s.db, `SELECT COUNT(*) FROM users WHERE username=?`, body.Username) > 0 {
		fail(c, 400, "用户名已存在")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	res, err := s.db.Exec(`INSERT INTO users(username,password_hash,full_name,role,email,enabled,created_at) VALUES(?,?,?,?,?,?,?)`,
		body.Username, hashPassword(body.Password), body.FullName, body.Role, body.Email, enabled, dbNow())
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	s.writeAudit(currentUser(c).Username, "create_user", body.Username, "角色 "+body.Role, clientIP(c), "success")
	c.JSON(201, map[string]any{"id": id, "message": "用户已创建"})
}

func (s *Server) updateUser(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "用户 ID 非法")
		return
	}
	u, err := s.getUserByID(id)
	if err != nil {
		fail(c, 404, "用户不存在")
		return
	}
	var raw map[string]any
	if err := c.ShouldBindJSON(&raw); err != nil {
		fail(c, 400, "请求格式错误")
		return
	}
	if v, ok := raw["full_name"]; ok {
		u.FullName = asStr(v)
	}
	if v, ok := raw["email"]; ok {
		u.Email = asStr(v)
	}
	if v, ok := raw["role"]; ok {
		if _, valid := roleLabels[asStr(v)]; !valid {
			fail(c, 400, "角色非法")
			return
		}
		u.Role = asStr(v)
	}
	if v, ok := raw["enabled"]; ok {
		if b, ok := v.(bool); ok {
			u.Enabled = b
		}
	}
	_, err = s.db.Exec(`UPDATE users SET full_name=?,role=?,email=?,enabled=? WHERE id=?`,
		u.FullName, u.Role, u.Email, u.Enabled, id)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	s.writeAudit(currentUser(c).Username, "update_user", u.Username, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已更新"})
}

func (s *Server) deleteUser(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "用户 ID 非法")
		return
	}
	u, err := s.getUserByID(id)
	if err != nil {
		fail(c, 404, "用户不存在")
		return
	}
	if u.Username == currentUser(c).Username {
		fail(c, 400, "不能删除当前登录用户")
		return
	}
	_, _ = s.db.Exec(`DELETE FROM users WHERE id=?`, id)
	s.writeAudit(currentUser(c).Username, "delete_user", u.Username, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "已删除用户 " + u.Username})
}

func (s *Server) resetPassword(c *Context) {
	id, err := parseID(c, "id")
	if err != nil {
		fail(c, 400, "用户 ID 非法")
		return
	}
	u, err := s.getUserByID(id)
	if err != nil {
		fail(c, 404, "用户不存在")
		return
	}
	var body struct {
		NewPassword string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.NewPassword) < 8 {
		fail(c, 400, "新密码长度不能少于 8 位")
		return
	}
	_, _ = s.db.Exec(`UPDATE users SET password_hash=? WHERE id=?`, hashPassword(body.NewPassword), id)
	s.writeAudit(currentUser(c).Username, "reset_password", u.Username, "", clientIP(c), "success")
	c.JSON(200, map[string]string{"message": "密码已重置"})
}

func (s *Server) listAuditLogs(c *Context) {
	where := []string{}
	args := []any{}
	if v := c.Query("action"); v != "" {
		where = append(where, "action=?")
		args = append(args, v)
	}
	if v := c.Query("username"); v != "" {
		where = append(where, "username=?")
		args = append(args, v)
	}
	limit := c.QueryInt("limit", 200)
	if limit < 1 || limit > 2000 {
		limit = 200
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, limit)
	rows, err := s.db.Query(`SELECT `+auditCols+` FROM audit_logs`+cond+` ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		a, err := scanAudit(rows)
		if err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": a.ID, "username": a.Username, "action": a.Action,
			"target": a.Target, "detail": a.Detail, "client_ip": a.ClientIP,
			"result": a.Result, "created_at": timeValue(a.CreatedAt),
		})
	}
	rows.Close()
	c.JSON(200, map[string]any{"items": items})
}
