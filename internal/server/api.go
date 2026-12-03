package server

import (
	"net/http"
	"os"
	"strings"
)

type authUser struct {
	ID       int64
	Username string
	Role     string
	FullName string
	Email    string
}

func (s *Server) authMiddleware() Middleware {
	return func(c *Context) bool {
		token := ""
		auth := c.GetHeader("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
		if token == "" {
			token = c.Query("token")
		}
		if token == "" {
			token = c.GetHeader("X-Token")
		}
		if token == "" {
			fail(c, http.StatusUnauthorized, "未提供认证令牌")
			return false
		}
		claims, err := parseToken(s.cfg, token)
		if err != nil {
			fail(c, http.StatusUnauthorized, "令牌无效或已过期")
			return false
		}
		u, err := s.getUserByName(claims.Sub)
		if err != nil || !u.Enabled {
			fail(c, http.StatusUnauthorized, "用户不存在或已停用")
			return false
		}
		c.Set("user", &authUser{ID: u.ID, Username: u.Username, Role: u.Role, FullName: u.FullName, Email: u.Email})
		return true
	}
}

func currentUser(c *Context) *authUser {
	v, ok := c.Get("user")
	if !ok {
		return nil
	}
	u, _ := v.(*authUser)
	return u
}

func requireRole(role string) Middleware {
	return func(c *Context) bool {
		u := currentUser(c)
		if u == nil || !hasPermission(u.Role, role) {
			fail(c, http.StatusForbidden, "权限不足，需要 "+role+" 及以上角色")
			return false
		}
		return true
	}
}

func (s *Server) setupRouter() *Router {
	r := NewRouter()
	r.Use(func(c *Context) bool {
		c.W.Header().Set("Access-Control-Allow-Origin", "*")
		c.W.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Token")
		c.W.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		if c.R.Method == http.MethodOptions {
			c.W.WriteHeader(http.StatusNoContent)
			return false
		}
		return true
	})

	r.GET("/api/health", func(c *Context) {
		c.JSON(http.StatusOK, map[string]string{"status": "ok", "service": "ops-center"})
	})
	r.POST("/api/auth/login", s.loginHandler)

	api := s.authMiddleware()
	readonly := requireRole("readonly")
	operator := requireRole("operator")
	admin := requireRole("admin")

	r.GET("/api/auth/me", s.meHandler, api)
	r.POST("/api/auth/change-password", s.changePasswordHandler, api)

	r.GET("/api/accounts", s.listAccounts, api, readonly)
	r.POST("/api/accounts", s.createAccount, api, admin)
	r.PUT("/api/accounts/:id", s.updateAccount, api, admin)
	r.DELETE("/api/accounts/:id", s.deleteAccount, api, admin)
	r.POST("/api/accounts/:id/test", s.testAccount, api, operator)
	r.POST("/api/accounts/:id/sync", s.syncOneAccount, api, operator)
	r.POST("/api/accounts/sync-all", s.syncAllAccounts, api, operator)

	r.GET("/api/apps", s.listApps, api, readonly)
	r.POST("/api/apps", s.createApp, api, operator)
	r.PUT("/api/apps/:id", s.updateApp, api, operator)
	r.DELETE("/api/apps/:id", s.deleteApp, api, operator)
	r.POST("/api/apps/:id/bind", s.bindResources, api, operator)
	r.POST("/api/apps/:id/unbind", s.unbindResources, api, operator)
	r.POST("/api/apps/recompute", s.recomputeApps, api, operator)
	r.POST("/api/apps/parse-preview", s.parsePreview, api, readonly)

	r.GET("/api/resources", s.listResources, api, readonly)
	r.GET("/api/resources/summary", s.resourceSummary, api, readonly)
	r.GET("/api/resources/environments", s.listEnvironments, api, readonly)
	r.POST("/api/resources/:id/refresh", s.refreshResourceHandler, api, operator)
	r.POST("/api/resources/refresh-status", s.refreshManyResources, api, operator)
	r.PUT("/api/resources/:id", s.updateResource, api, operator)
	r.POST("/api/resources/batch-assign", s.batchAssign, api, operator)

	r.GET("/api/operations", s.listTasks, api, readonly)
	r.GET("/api/operations/stats/summary", s.taskStats, api, readonly)
	r.GET("/api/operations/running", s.runningTasks, api, readonly)
	r.POST("/api/operations/execute", s.executeOperation, api, operator)
	r.POST("/api/operations/:id/close", s.closeTask, api, operator)
	r.GET("/api/operations/:id", s.getTaskHandler, api, readonly)

	r.GET("/api/schedules", s.listPolicies, api, readonly)
	r.POST("/api/schedules", s.createPolicy, api, operator)
	r.PUT("/api/schedules/:id", s.updatePolicy, api, operator)
	r.DELETE("/api/schedules/:id", s.deletePolicy, api, operator)
	r.POST("/api/schedules/:id/toggle", s.togglePolicy, api, operator)
	r.POST("/api/schedules/:id/run", s.runPolicy, api, operator)
	r.GET("/api/schedules/logs", s.listScheduleLogs, api, readonly)

	r.GET("/api/settings/sync-cron", s.getSyncCron, api, readonly)
	r.PUT("/api/settings/sync-cron", s.putSyncCron, api, operator)

	r.GET("/api/users", s.listUsers, api, admin)
	r.POST("/api/users", s.createUser, api, admin)
	r.PUT("/api/users/:id", s.updateUser, api, admin)
	r.DELETE("/api/users/:id", s.deleteUser, api, admin)
	r.POST("/api/users/:id/reset-password", s.resetPassword, api, admin)
	r.GET("/api/users/audit-logs", s.listAuditLogs, api, readonly)

	if _, err := os.Stat(s.cfg.StaticDir); err == nil {
		r.staticDir = s.cfg.StaticDir
	}
	return r
}
