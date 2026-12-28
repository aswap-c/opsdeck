package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"opsplatform/internal/auth"
	"opsplatform/internal/config"
	"opsplatform/internal/middleware"
	"opsplatform/internal/model"
	"opsplatform/internal/service"
	"opsplatform/web"
)

func NewRouter(cfg *config.Config, db *gorm.DB, execSvc *service.ExecService, deploySvc *service.DeployService, sched *service.Scheduler) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	dialer := service.NewHostDialer(db, cfg.SecretKey)
	h := &handler{cfg: cfg, db: db, dialer: dialer, exec: execSvc, deploy: deploySvc, sched: sched, plugin: service.NewPluginService(db, dialer, cfg.PluginDir)}

	r.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now()})
	})
	r.POST("/api/auth/login", h.login)

	api := r.Group("/api")
	api.Use(middleware.Auth(cfg.JWTSecret))
	{
		api.GET("/auth/me", h.me)
		api.POST("/auth/password", h.changePassword)

		api.GET("/hosts", h.listHosts)
		api.GET("/hosts/:id", h.getHost)
		api.GET("/accounts", h.listAccounts)
		api.GET("/groups", h.getGroups)
		api.GET("/jump-routes", h.listJumpRoutes)

		api.GET("/executions", h.listExecutions)
		api.GET("/executions/:id", h.getExecution)
		api.GET("/cron", h.listCron)
		api.GET("/audits", h.listAudits)
		api.GET("/dashboard/summary", h.dashboard)
		api.GET("/terminal-sessions", h.listTerminalSessions)
		api.GET("/terminal-sessions/:id", h.getTerminalSession)
		api.GET("/rdp-sessions/:id/video", h.getRdpSessionVideo)
		api.GET("/deploy/templates", h.listDeployTemplates)
		api.GET("/deploy/runs", h.listDeployRuns)
		api.GET("/deploy/runs/:id", h.getDeployRun)
		api.GET("/plugins", h.listPlugins)
		api.GET("/plugins/runs", h.listPluginRuns)
		api.GET("/plugins/runs/:id", h.getPluginRun)
		api.GET("/plugins/:id/ui", h.getPluginUI)

		write := api.Group("")
		write.Use(middleware.RequireRole(model.RoleAdmin, model.RoleOperator))
		{
			write.GET("/terminal", h.terminal)
			write.DELETE("/terminal-sessions/:id", h.deleteTerminalSession)
			write.POST("/rdp-sessions", h.createRdpSession)
			write.POST("/rdp-sessions/:id/chunks", h.uploadRdpChunk)
			write.POST("/rdp-sessions/:id/finish", h.finishRdpSession)
			write.GET("/sftp/list", h.sftpList)
			write.GET("/sftp/download", h.sftpDownload)
			write.POST("/sftp/upload", h.sftpUpload)

			write.POST("/deploy/templates", h.createDeployTemplate)
			write.PUT("/deploy/templates/:id", h.updateDeployTemplate)
			write.DELETE("/deploy/templates/:id", h.deleteDeployTemplate)
			write.POST("/deploy/templates/:id/files", h.uploadDeployTemplateFile)
			write.DELETE("/deploy/templates/:id/files/:fileId", h.deleteDeployTemplateFile)
			write.POST("/deploy/runs", h.startDeployRun)
			write.DELETE("/deploy/runs/:id", h.deleteDeployRun)
			write.POST("/hosts", h.createHost)
			write.POST("/accounts", h.createAccount)
			write.PUT("/accounts/:id", h.updateAccount)
			write.DELETE("/accounts/:id", h.deleteAccount)
			write.POST("/host-check", h.checkHost)
			write.POST("/groups", h.createGroup)
			write.DELETE("/groups/:id", h.deleteGroup)
			write.POST("/jump-routes", h.createJumpRoute)
			write.PUT("/jump-routes/:id", h.updateJumpRoute)
			write.DELETE("/jump-routes/:id", h.deleteJumpRoute)
			write.PUT("/hosts/:id", h.updateHost)
			write.DELETE("/hosts/:id", h.deleteHost)
			write.POST("/hosts/:id/test", h.testHost)
			write.GET("/hosts/:id/rdp-credentials", h.rdpCredentials)
			write.GET("/rdp/proxy", h.rdpProxy)

			write.POST("/exec", h.runExec)
			write.DELETE("/executions/:id", h.deleteExecution)

			write.POST("/cron", h.createCron)
			write.PUT("/cron/:id", h.updateCron)
			write.DELETE("/cron/:id", h.deleteCron)
			write.POST("/cron/:id/run", h.runCronNow)
			write.POST("/plugins/:id/run", h.runPlugin)
		}

		pluginAdmin := api.Group("/plugins")
		pluginAdmin.Use(middleware.RequireRole(model.RoleAdmin))
		{
			pluginAdmin.GET("/:id/console", h.pluginConsole)
			pluginAdmin.POST("", h.uploadPlugin)
			pluginAdmin.PUT("/:id", h.updatePlugin)
			pluginAdmin.DELETE("/:id", h.deletePlugin)
		}

		admin := api.Group("/users")
		admin.Use(middleware.RequireRole(model.RoleAdmin))
		{
			admin.GET("", h.listUsers)
			admin.POST("", h.createUser)
			admin.PUT("/:id", h.updateUser)
			admin.DELETE("/:id", h.deleteUser)
		}

		userGroups := api.Group("/user-groups")
		userGroups.Use(middleware.RequireRole(model.RoleAdmin))
		{
			userGroups.GET("", h.listUserGroups)
			userGroups.POST("", h.createUserGroup)
			userGroups.PUT("/:id", h.updateUserGroup)
			userGroups.DELETE("/:id", h.deleteUserGroup)
		}

		hostGrants := api.Group("/host-grants")
		hostGrants.Use(middleware.RequireRole(model.RoleAdmin))
		{
			hostGrants.GET("", h.listHostGrants)
			hostGrants.POST("", h.createHostGrant)
			hostGrants.PUT("/:id", h.updateHostGrant)
			hostGrants.DELETE("/:id", h.deleteHostGrant)
		}

		settings := api.Group("")
		settings.Use(middleware.RequireRole(model.RoleAdmin))
		{
			settings.GET("/settings", h.getSettings)
			settings.PUT("/settings", h.updateSettings)
			settings.POST("/settings/cleanup-records", h.cleanupOperationRecords)
		}
	}

	r.NoRoute(serveWeb)
	return r
}

// serveWeb 提供内嵌的管理后台静态资源；非静态路径回退到 index.html（前端 hash 路由）。
func serveWeb(c *gin.Context) {
	reqPath := c.Request.URL.Path
	if reqPath == "/api" || strings.HasPrefix(reqPath, "/api/") {
		c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在"})
		return
	}

	clean := strings.TrimPrefix(reqPath, "/")
	if clean == "" {
		clean = "index.html"
	}
	data, err := web.FS.ReadFile(clean)
	if err != nil {
		clean = "index.html"
		data, err = web.FS.ReadFile(clean)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
	}

	contentTypes := map[string]string{
		".html": "text/html; charset=utf-8",
		".css":  "text/css; charset=utf-8",
		".js":   "application/javascript; charset=utf-8",
		".svg":  "image/svg+xml",
		".png":  "image/png",
		".wasm": "application/wasm",
		".ico":  "image/x-icon",
	}
	ext := ""
	if i := strings.LastIndex(clean, "."); i >= 0 {
		ext = strings.ToLower(clean[i:])
	}
	ct, ok := contentTypes[ext]
	if !ok {
		ct = "application/octet-stream"
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, ct, data)
}

type loginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *handler) login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请输入用户名和密码")
		return
	}
	username := strings.TrimSpace(req.Username)

	var user model.User
	if err := h.db.Where("username = ?", username).First(&user).Error; err != nil {
		writeAuditAs(h.db, username, "登录失败", username, "用户名不存在", c.ClientIP())
		fail(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		writeAuditAs(h.db, username, "登录失败", username, "密码错误", c.ClientIP())
		fail(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}

	token, exp, err := auth.GenerateToken(h.cfg.JWTSecret, &user)
	if err != nil {
		fail(c, http.StatusInternalServerError, "生成登录凭证失败")
		return
	}
	writeAuditAs(h.db, user.Username, "登录", user.Username, "登录成功", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{
		"token":      token,
		"expires_at": exp,
		"user":       user,
	})
}

func (h *handler) me(c *gin.Context) {
	var user model.User
	if err := h.db.First(&user, ctxUserID(c)).Error; err != nil {
		fail(c, http.StatusUnauthorized, "用户不存在或已被删除")
		return
	}
	c.JSON(http.StatusOK, user)
}

type changePasswordReq struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=6"`
}

func (h *handler) changePassword(c *gin.Context) {
	var req changePasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "新密码长度至少为 6 位")
		return
	}
	var user model.User
	if err := h.db.First(&user, ctxUserID(c)).Error; err != nil {
		fail(c, http.StatusUnauthorized, "用户不存在")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.OldPassword)); err != nil {
		fail(c, http.StatusBadRequest, "原密码不正确")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "密码加密失败")
		return
	}
	if err := h.db.Model(&user).Update("password", string(hash)).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存新密码失败")
		return
	}
	writeAudit(c, h.db, "修改密码", user.Username, "用户修改了登录密码")
	c.JSON(http.StatusOK, gin.H{"message": "密码修改成功"})
}
