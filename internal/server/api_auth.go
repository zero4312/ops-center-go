package server

import (
	"net/http"
)

type loginBody struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type changePwdBody struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func userBrief(u *User) map[string]any {
	return map[string]any{
		"id": u.ID, "username": u.Username, "full_name": u.FullName,
		"role": u.Role, "email": u.Email,
	}
}

func (s *Server) loginHandler(c *Context) {
	var body loginBody
	if err := c.ShouldBindJSON(&body); err != nil || body.Username == "" || body.Password == "" {
		fail(c, http.StatusBadRequest, "用户名和密码不能为空")
		return
	}
	u, err := s.getUserByName(body.Username)
	if err != nil || !u.Enabled || !verifyPassword(body.Password, u.PasswordHash) {
		s.writeAudit(body.Username, "login", "登录", "用户名或密码错误", clientIP(c), "failed")
		fail(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	_, _ = s.db.Exec(`UPDATE users SET last_login_at=? WHERE id=?`, dbNow(), u.ID)
	token := createToken(s.cfg, u.Username, u.Role, u.FullName)
	s.writeAudit(u.Username, "login", "登录", "角色 "+u.Role, clientIP(c), "success")
	c.JSON(http.StatusOK, map[string]any{"token": token, "user": userBrief(u)})
}

func (s *Server) meHandler(c *Context) {
	u := currentUser(c)
	c.JSON(http.StatusOK, map[string]any{
		"id": u.ID, "username": u.Username, "full_name": u.FullName,
		"role": u.Role, "email": u.Email,
	})
}

func (s *Server) changePasswordHandler(c *Context) {
	var body changePwdBody
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	if len(body.NewPassword) < 8 {
		fail(c, http.StatusBadRequest, "新密码长度不能少于 8 位")
		return
	}
	u := currentUser(c)
	full, err := s.getUserByID(u.ID)
	if err != nil || !verifyPassword(body.OldPassword, full.PasswordHash) {
		fail(c, http.StatusBadRequest, "原密码不正确")
		return
	}
	_, _ = s.db.Exec(`UPDATE users SET password_hash=? WHERE id=?`, hashPassword(body.NewPassword), u.ID)
	s.writeAudit(u.Username, "change_password", u.Username, "", clientIP(c), "success")
	c.JSON(http.StatusOK, map[string]string{"message": "密码已修改"})
}
