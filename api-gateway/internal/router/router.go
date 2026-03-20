// Package router 路由配置
package router

import (
	"github.com/cloudphone/api-gateway/internal/handler"
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/gin-gonic/gin"
)

// Handlers 所有 Handler 的集合
type Handlers struct {
	Auth    *handler.AuthHandler
	User    *handler.UserHandler
	Device  *handler.DeviceHandler
	Backup  *handler.BackupHandler
	Billing *handler.BillingHandler
	Recycle *handler.RecycleHandler
	Agent   *handler.AgentHandler
}

// WebSocketHandler WebSocket 处理器接口
type WebSocketHandler interface {
	HandleDeviceStream(c *gin.Context)
	HandleAgentConnection(c *gin.Context)
	HandleGetStats(c *gin.Context)
}

// Setup 设置路由
func Setup(engine *gin.Engine, handlers *Handlers, jwtService *jwt.JWTService, wsHandler WebSocketHandler) {
	// 健康检查端点
	engine.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// API v1 路由组
	v1 := engine.Group("/api/v1")
	{
		// ==================== 认证接口 ====================
		auth := v1.Group("/auth")
		{
			auth.POST("/register", handlers.Auth.Register)
			auth.POST("/login", handlers.Auth.Login)
			auth.POST("/forgot-password", handlers.Auth.ForgotPassword)
			auth.POST("/reset-password", handlers.Auth.ResetPassword)
			auth.POST("/verify-email", handlers.Auth.VerifyEmail)
			auth.POST("/resend-verification", handlers.Auth.ResendVerification)

			// 需要 Token 的接口
			authAuth := auth.Group("")
			authAuth.Use(middleware.AuthMiddleware(jwtService))
			{
				authAuth.POST("/logout", handlers.Auth.Logout)
				authAuth.GET("/sessions", handlers.Auth.GetSessions)
				authAuth.DELETE("/sessions/:id", handlers.Auth.DeleteSession)
				authAuth.POST("/sessions/logout-all", handlers.Auth.LogoutAll)
				authAuth.POST("/2fa/enable", handlers.Auth.Enable2FA)
				authAuth.POST("/2fa/verify", handlers.Auth.Verify2FA)
				authAuth.POST("/2fa/disable", handlers.Auth.Disable2FA)
			}
		}

		// 需要认证的路由组
		authGroup := v1.Group("")
		authGroup.Use(middleware.AuthMiddleware(jwtService))
		{
			// ==================== 用户接口 ====================
			users := authGroup.Group("/users")
			{
				users.GET("/me", handlers.User.GetCurrentUser)
				users.PUT("/me", handlers.User.UpdateCurrentUser)
				users.PUT("/me/password", handlers.User.ChangePassword)
				users.GET("/me/usage", handlers.User.GetUsage)
				users.GET("/me/plan", handlers.User.GetPlan)
			}

			// ==================== 设备接口 ====================
			devices := authGroup.Group("/devices")
			{
				devices.GET("", handlers.Device.List)
				devices.POST("", handlers.Device.Create)
				devices.GET("/:id", handlers.Device.Get)
				devices.PUT("/:id", handlers.Device.Update)
				devices.DELETE("/:id", handlers.Device.Delete)
				devices.POST("/:id/start", handlers.Device.Start)
				devices.POST("/:id/stop", handlers.Device.Stop)
				devices.POST("/:id/restart", handlers.Device.Restart)
				devices.POST("/:id/clone", handlers.Device.Clone)

				// 批量操作
				devices.POST("/batch/start", handlers.Device.BatchStart)
				devices.POST("/batch/stop", handlers.Device.BatchStop)
				devices.POST("/batch/delete", handlers.Device.BatchDelete)
				devices.POST("/batch/move", handlers.Device.BatchMoveToGroup)
				devices.POST("/batch/tags", handlers.Device.BatchAddTags)

				// 批量流会话 (多屏预览)
				devices.POST("/stream-sessions/batch", handlers.Device.BatchStreamSessions)

				// 设备监控
				devices.GET("/:id/metrics", handlers.Device.GetMetrics)
				devices.GET("/:id/screenshot", handlers.Device.GetScreenshot)
				devices.POST("/:id/recording/start", handlers.Device.StartRecording)
				devices.POST("/:id/recording/stop", handlers.Device.StopRecording)
				devices.GET("/:id/recordings", handlers.Device.GetRecordings)

				// 流会话 (JWT session token)
				devices.GET("/:id/stream-session", handlers.Device.GetStreamSession)
				devices.POST("/:id/release-session", handlers.Device.ReleaseSession)

				// 设备定时任务
				devices.POST("/:id/schedule", handlers.Device.CreateSchedule)
				devices.GET("/:id/schedule", handlers.Device.GetSchedule)
				devices.DELETE("/:id/schedule", handlers.Device.DeleteSchedule)

				// 文件传输
				devices.POST("/:id/files/upload", handlers.Device.UploadFile)
				devices.GET("/:id/files/download", handlers.Device.DownloadFile)
				devices.GET("/:id/files", handlers.Device.ListFiles)
				devices.DELETE("/:id/files", handlers.Device.DeleteFile)
			}

			// ==================== 设备分组接口 ====================
			groups := authGroup.Group("/device-groups")
			{
				groups.GET("", handlers.Device.ListGroups)
				groups.POST("", handlers.Device.CreateGroup)
				groups.GET("/tree", handlers.Device.GetGroupTree)
				groups.GET("/:id", handlers.Device.GetGroup)
				groups.PUT("/:id", handlers.Device.UpdateGroup)
				groups.DELETE("/:id", handlers.Device.DeleteGroup)
				groups.POST("/:id/move", handlers.Device.MoveGroup)
				groups.GET("/:id/devices", handlers.Device.GetGroupDevices)
			}

			// ==================== 备份接口 ====================
			backups := authGroup.Group("/backups")
			{
				backups.GET("", handlers.Backup.List)
				backups.POST("", handlers.Backup.Create)
				backups.GET("/:id/download", handlers.Backup.Download)
				backups.POST("/:id/verify", handlers.Backup.Verify)
				backups.DELETE("/:id", handlers.Backup.Delete)
			}

			// 设备备份接口
			devices.GET("/:id/backups", handlers.Backup.GetDeviceBackups)
			devices.POST("/:id/restore", handlers.Backup.Restore)

			// ==================== 回收站接口 ====================
			recycleBin := authGroup.Group("/recycle-bin")
			{
				recycleBin.GET("", handlers.Recycle.List)
				recycleBin.GET("/stats", handlers.Recycle.Stats)
				recycleBin.POST("/:id/restore", handlers.Recycle.Restore)
				recycleBin.DELETE("/:id", handlers.Recycle.Delete)
				recycleBin.DELETE("", handlers.Recycle.Clear)
			}

			// ==================== 计费接口 ====================
			billing := authGroup.Group("/billing")
			{
				billing.GET("/balance", handlers.Billing.GetBalance)
				billing.PUT("/settings", handlers.Billing.UpdateSettings)
				billing.GET("/transactions", handlers.Billing.GetTransactions)
				billing.GET("/usage", handlers.Billing.GetUsage)
				billing.GET("/sessions", handlers.Billing.GetSessions)
				billing.GET("/quota/prices", handlers.Billing.GetQuotaPrices)
				billing.POST("/quota/purchase", handlers.Billing.PurchaseQuota)
			}

			// ==================== 自动化接口 ====================
			scripts := authGroup.Group("/scripts")
			{
				scripts.GET("", handlers.Device.ListScripts)
				scripts.POST("", handlers.Device.CreateScript)
				scripts.GET("/:id", handlers.Device.GetScript)
				scripts.PUT("/:id", handlers.Device.UpdateScript)
				scripts.DELETE("/:id", handlers.Device.DeleteScript)
			}

			tasks := authGroup.Group("/automation")
			{
				tasks.GET("/tasks", handlers.Device.ListTasks)
				tasks.POST("/tasks", handlers.Device.CreateTask)
				tasks.GET("/tasks/:id", handlers.Device.GetTask)
				tasks.POST("/tasks/:id/cancel", handlers.Device.CancelTask)
				tasks.POST("/tasks/:id/retry", handlers.Device.RetryTask)

				// 定时任务计划
				tasks.GET("/schedules", handlers.Device.ListSchedules)
				tasks.POST("/schedules", handlers.Device.CreateSchedule)
				tasks.GET("/schedules/:id", handlers.Device.GetSchedule)
				tasks.PUT("/schedules/:id", handlers.Device.UpdateSchedule)
				tasks.DELETE("/schedules/:id", handlers.Device.DeleteSchedule)
				tasks.POST("/schedules/:id/trigger", handlers.Device.TriggerSchedule)
				tasks.POST("/schedules/:id/pause", handlers.Device.PauseSchedule)
				tasks.POST("/schedules/:id/resume", handlers.Device.ResumeSchedule)
			}

			// ==================== 代理接口 ====================
			proxies := authGroup.Group("/proxies")
			{
				proxies.GET("", handlers.Device.ListProxies)
				proxies.POST("", handlers.Device.CreateProxy)
				proxies.POST("/import", handlers.Device.ImportProxies)
				proxies.GET("/:id", handlers.Device.GetProxy)
				proxies.PUT("/:id", handlers.Device.UpdateProxy)
				proxies.DELETE("/:id", handlers.Device.DeleteProxy)
				proxies.POST("/:id/test", handlers.Device.TestProxy)
				proxies.POST("/batch/test", handlers.Device.BatchTestProxies)
			}

			// ==================== 应用市场接口 ====================
			apps := authGroup.Group("/apps")
			{
				apps.GET("/categories", handlers.Device.GetAppCategories)
				apps.GET("", handlers.Device.ListApps)
				apps.GET("/:id", handlers.Device.GetApp)
				apps.POST("/:id/install", handlers.Device.InstallApp)
				apps.POST("/batch/install", handlers.Device.BatchInstallApps)
				apps.GET("/installed", handlers.Device.GetInstalledApps)
				apps.DELETE("/installed/:id", handlers.Device.UninstallApp)
				apps.POST("/upload", handlers.Device.UploadApp)
				apps.GET("/search", handlers.Device.SearchApps)
			}

			// ==================== 通知接口 ====================
			notifications := authGroup.Group("/notifications")
			{
				notifications.GET("", handlers.Device.GetNotifications)
				notifications.POST("/read", handlers.Device.MarkNotificationsRead)
				notifications.POST("/read-all", handlers.Device.MarkAllNotificationsRead)
				notifications.DELETE("/:id", handlers.Device.DeleteNotification)
				notifications.GET("/settings", handlers.Device.GetNotificationSettings)
				notifications.PUT("/settings", handlers.Device.UpdateNotificationSettings)
			}

			// ==================== API Key 接口 ====================
			apiKeys := authGroup.Group("/api-keys")
			{
				apiKeys.GET("", handlers.Device.ListAPIKeys)
				apiKeys.POST("", handlers.Device.CreateAPIKey)
				apiKeys.PUT("/:id", handlers.Device.UpdateAPIKey)
				apiKeys.DELETE("/:id", handlers.Device.DeleteAPIKey)
				apiKeys.POST("/:id/regenerate", handlers.Device.RegenerateAPIKey)
			}

			// ==================== 安全接口 ====================
			security := authGroup.Group("/security")
			{
				security.GET("/login-history", handlers.Device.GetLoginHistory)
				security.GET("/audit-logs", handlers.Device.GetAuditLogs)
				security.GET("/ip-whitelist", handlers.Device.GetIPWhitelist)
				security.POST("/ip-whitelist", handlers.Device.AddIPWhitelist)
				security.DELETE("/ip-whitelist/:id", handlers.Device.DeleteIPWhitelist)
				security.PUT("/ip-whitelist/toggle", handlers.Device.ToggleIPWhitelist)
			}
		}

		// ==================== 代理商接口 ====================
		reseller := v1.Group("/reseller")
		reseller.Use(middleware.AuthMiddleware(jwtService))
		reseller.Use(middleware.RequireRoles("reseller", "admin", "super_admin"))
		{
			reseller.GET("/users", handlers.User.GetSubUsers)
			reseller.POST("/users", handlers.User.CreateSubUser)
			reseller.GET("/balance", handlers.Billing.GetResellerBalance)
			reseller.POST("/users/:id/gift", handlers.Billing.GiftBalance)
		}

		// ==================== 管理员接口 ====================
		admin := v1.Group("/admin")
		admin.Use(middleware.AuthMiddleware(jwtService))
		admin.Use(middleware.RequireRoles("admin", "super_admin"))
		{
			// 用户管理
			admin.GET("/users", handlers.User.ListUsers)
			admin.GET("/users/:id", handlers.User.GetUser)
			admin.PUT("/users/:id", handlers.User.UpdateUser)
			admin.PUT("/users/:id/role", handlers.User.UpdateUserRole)
			admin.PUT("/users/:id/quota", handlers.User.UpdateUserQuota)
			admin.POST("/users/:id/suspend", handlers.User.SuspendUser)
			admin.POST("/users/:id/activate", handlers.User.ActivateUser)
			admin.DELETE("/users/:id", handlers.User.DeleteUser)

			// 计费管理
			admin.POST("/users/:id/balance", handlers.Billing.AdminAddBalance)
			admin.GET("/billing/overview", handlers.Billing.GetBillingOverview)
			admin.GET("/billing/transactions", handlers.Billing.GetAdminTransactions)

			// ==================== Agent 管理接口 ====================
			agents := admin.Group("/agents")
			{
				agents.GET("", handlers.Agent.ListAgents)
				agents.GET("/stats", handlers.Agent.GetAgentStats)
				agents.GET("/:agent_id", handlers.Agent.GetAgent)
			}

			// 调度器管理
			admin.GET("/scheduler/strategy", handlers.Agent.GetSchedulerStrategy)
			admin.PUT("/scheduler/strategy", handlers.Agent.SetSchedulerStrategy)
			admin.GET("/scheduler/stats", handlers.Agent.GetSchedulerStats)
		}

		// 超级管理员接口
		superAdmin := v1.Group("/admin")
		superAdmin.Use(middleware.AuthMiddleware(jwtService))
		superAdmin.Use(middleware.RequireRoles("super_admin"))
		{
			superAdmin.GET("/overview", handlers.User.GetSystemOverview)
		}
	}

	// WebSocket 路由
	if wsHandler != nil {
		engine.GET("/ws/device/:id", wsHandler.HandleDeviceStream)
		engine.GET("/ws/agent", wsHandler.HandleAgentConnection)
		engine.GET("/ws/stats", wsHandler.HandleGetStats)
	}
}
