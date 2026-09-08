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
	Auth          *handler.AuthHandler
	User          *handler.UserHandler
	Device        *handler.DeviceHandler
	StreamSession *handler.StreamSessionHandler
	DeviceGroup   *handler.DeviceGroupHandler
	Automation    *handler.AutomationHandler
	Proxy         *handler.ProxyHandler
	AppMarket     *handler.AppMarketHandler
	Notification  *handler.NotificationHandler
	APIKey        *handler.APIKeyHandler
	Security      *handler.SecurityHandler
	Backup        *handler.BackupHandler
	Billing       *handler.BillingHandler
	Recycle       *handler.RecycleHandler
	Agent         *handler.AgentHandler
	FileLibrary   *handler.FileLibraryHandler
}

// WebSocketHandler WebSocket 处理器接口
type WebSocketHandler interface {
	HandleDeviceStream(c *gin.Context)
	HandleAgentConnection(c *gin.Context)
	HandleGetStats(c *gin.Context)
	HandleUserNotify(c *gin.Context)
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
				devices.POST("/batch/restart", handlers.Device.BatchRestart)
				devices.POST("/batch/delete", handlers.Device.BatchDelete)
				devices.POST("/batch/move", handlers.Device.BatchMoveToGroup)
				devices.POST("/batch/tags", handlers.Device.BatchAddTags)
				devices.POST("/batch/capture", handlers.Device.BatchCapture)
				devices.POST("/batch/control", handlers.Device.BatchControl)

				// 批量流会话 (多屏预览)
				devices.POST("/stream-sessions/batch", handlers.StreamSession.BatchStreamSessions)

				// 设备监控
				devices.GET("/:id/metrics", handlers.Device.GetMetrics)
				devices.GET("/:id/screenshot", handlers.Device.GetScreenshot)
				devices.POST("/:id/pick-color", handlers.Device.PickColor)
				devices.POST("/:id/pick-colors", handlers.Device.PickColors)
				devices.POST("/:id/find-multi-color", handlers.Device.FindMultiColor)
				devices.POST("/:id/cmp-color-ex", handlers.Device.CmpColorEx)
				devices.POST("/:id/recording/start", handlers.Device.StartRecording)
				devices.POST("/:id/recording/stop", handlers.Device.StopRecording)
				devices.GET("/:id/recordings", handlers.Device.GetRecordings)

				// 设备备份 (普通用户可查看)
				devices.GET("/:id/backups", handlers.Backup.GetDeviceBackups)

				// 流会话 (JWT session token)
				devices.GET("/:id/stream-session", handlers.StreamSession.GetStreamSession)
				devices.POST("/:id/release-session", handlers.StreamSession.ReleaseSession)
				devices.POST("/:id/refresh-session", handlers.StreamSession.RefreshSession)

				// 设备定时任务
				devices.POST("/:id/schedule", handlers.Automation.CreateSchedule)
				devices.GET("/:id/schedule", handlers.Automation.GetSchedule)
				devices.DELETE("/:id/schedule", handlers.Automation.DeleteScheduleTask)

				// 文件传输
				devices.POST("/:id/files/upload", handlers.Device.UploadFile)
				devices.GET("/:id/files/download", handlers.Device.DownloadFile)
				devices.GET("/:id/files", handlers.Device.ListFiles)
				devices.DELETE("/:id/files", handlers.Device.DeleteFile)

				// 剪贴板
				devices.POST("/:id/clipboard", handlers.Device.SetClipboard)
				devices.GET("/:id/clipboard", handlers.Device.GetClipboard)

				// 旋转
				devices.POST("/:id/rotate", handlers.Device.RotateDevice)

				// 定位模拟
				devices.POST("/:id/location", handlers.Device.MockLocation)
			}

			// ==================== 文件库接口 ====================
			fileLibrary := authGroup.Group("/files")
			{
				fileLibrary.POST("/upload", handlers.FileLibrary.Upload)
				fileLibrary.GET("", handlers.FileLibrary.List)
				fileLibrary.DELETE("/:id", handlers.FileLibrary.Delete)
				fileLibrary.POST("/:id/push", handlers.FileLibrary.PushToDevice)
				// 推送任务状态查询
				fileLibrary.GET("/push/tasks", handlers.FileLibrary.ListPushTasks)
				fileLibrary.GET("/push/tasks/:id", handlers.FileLibrary.GetPushTask)
			}

			// ==================== 设备分组接口 ====================
			groups := authGroup.Group("/device-groups")
			{
				groups.GET("", handlers.DeviceGroup.ListGroups)
				groups.POST("", handlers.DeviceGroup.CreateGroup)
				groups.GET("/tree", handlers.DeviceGroup.GetGroupTree)
				groups.GET("/:id", handlers.DeviceGroup.GetGroup)
				groups.PUT("/:id", handlers.DeviceGroup.UpdateGroup)
				groups.DELETE("/:id", handlers.DeviceGroup.DeleteGroup)
				groups.POST("/:id/move", handlers.DeviceGroup.MoveGroup)
				groups.GET("/:id/devices", handlers.DeviceGroup.GetGroupDevices)
			}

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
				billing.GET("/settings", handlers.Billing.GetSettings)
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
				scripts.GET("", handlers.Automation.ListScripts)
				scripts.POST("", handlers.Automation.CreateScript)
				scripts.POST("/run", handlers.Automation.CreateTask)
				scripts.GET("/:id", handlers.Automation.GetScript)
				scripts.PUT("/:id", handlers.Automation.UpdateScript)
				scripts.DELETE("/:id", handlers.Automation.DeleteScript)
			}

			tasks := authGroup.Group("/automation")
			{
				tasks.GET("/tasks", handlers.Automation.ListTasks)
				tasks.POST("/tasks", handlers.Automation.CreateTask)
				tasks.GET("/tasks/:id", handlers.Automation.GetTask)
				tasks.POST("/tasks/:id/cancel", handlers.Automation.CancelTask)
				tasks.POST("/tasks/:id/retry", handlers.Automation.RetryTask)

				// 定时任务计划
				tasks.GET("/schedules", handlers.Automation.ListSchedules)
				tasks.POST("/schedules", handlers.Automation.CreateScheduleTask)
				tasks.GET("/schedules/:id", handlers.Automation.GetSchedule)
				tasks.PUT("/schedules/:id", handlers.Automation.UpdateSchedule)
				tasks.DELETE("/schedules/:id", handlers.Automation.DeleteScheduleTask)
				tasks.POST("/schedules/:id/trigger", handlers.Automation.TriggerSchedule)
				tasks.POST("/schedules/:id/pause", handlers.Automation.PauseSchedule)
				tasks.POST("/schedules/:id/resume", handlers.Automation.ResumeSchedule)
			}

			// ==================== 代理接口 ====================
			proxies := authGroup.Group("/proxies")
			{
				proxies.GET("", handlers.Proxy.ListProxies)
				proxies.POST("", handlers.Proxy.CreateProxy)
				proxies.POST("/import", handlers.Proxy.ImportProxies)
				proxies.GET("/:id", handlers.Proxy.GetProxy)
				proxies.PUT("/:id", handlers.Proxy.UpdateProxy)
				proxies.DELETE("/:id", handlers.Proxy.DeleteProxy)
				proxies.POST("/:id/test", handlers.Proxy.TestProxy)
				proxies.POST("/batch/test", handlers.Proxy.BatchTestProxies)
			}

			// ==================== Agent 节点接口（用户可查看在线节点） ====================
			authGroup.GET("/agents", handlers.Agent.ListAgents)

			// ==================== 应用市场接口 ====================
			apps := authGroup.Group("/apps")
			{
				apps.GET("/categories", handlers.AppMarket.GetAppCategories)
				apps.GET("", handlers.AppMarket.ListApps)
				// 静态子路径必须在 /:id 之前，否则被 Gin :id 吞掉
				apps.GET("/installed", handlers.AppMarket.GetInstalledApps)
				apps.GET("/search", handlers.AppMarket.SearchApps)
				apps.GET("/install/tasks", handlers.AppMarket.ListInstallTasks)
				apps.GET("/install/tasks/:id", handlers.AppMarket.GetInstallTask)
				apps.DELETE("/installed/:id", handlers.AppMarket.UninstallApp)
				apps.GET("/:id", handlers.AppMarket.GetApp)
				apps.PUT("/:id/category", handlers.AppMarket.UpdateAppCategory)
				apps.DELETE("/:id", handlers.AppMarket.DeleteApp)
				apps.POST("/:id/install", handlers.AppMarket.InstallApp)
				apps.POST("/batch/install", handlers.AppMarket.BatchInstallApps)
				apps.POST("/upload", handlers.AppMarket.UploadApp)
			}

			// ==================== 通知接口 ====================
			notifications := authGroup.Group("/notifications")
			{
				notifications.GET("", handlers.Notification.GetNotifications)
				notifications.POST("/read", handlers.Notification.MarkNotificationsRead)
				notifications.POST("/read-all", handlers.Notification.MarkAllNotificationsRead)
				notifications.DELETE("/:id", handlers.Notification.DeleteNotification)
				notifications.GET("/settings", handlers.Notification.GetNotificationSettings)
				notifications.PUT("/settings", handlers.Notification.UpdateNotificationSettings)
			}

			// ==================== API Key 接口 ====================
			apiKeys := authGroup.Group("/api-keys")
			{
				apiKeys.GET("", handlers.APIKey.ListAPIKeys)
				apiKeys.POST("", handlers.APIKey.CreateAPIKey)
				apiKeys.PUT("/:id", handlers.APIKey.UpdateAPIKey)
				apiKeys.DELETE("/:id", handlers.APIKey.DeleteAPIKey)
				apiKeys.POST("/:id/regenerate", handlers.APIKey.RegenerateAPIKey)
			}

			// ==================== 安全接口 ====================
			security := authGroup.Group("/security")
			{
				security.GET("/login-history", handlers.Security.GetLoginHistory)
				security.GET("/audit-logs", handlers.Security.GetAuditLogs)
				security.GET("/ip-whitelist", handlers.Security.GetIPWhitelist)
				security.POST("/ip-whitelist", handlers.Security.AddIPWhitelist)
				security.DELETE("/ip-whitelist/:id", handlers.Security.DeleteIPWhitelist)
				security.PUT("/ip-whitelist/toggle", handlers.Security.ToggleIPWhitelist)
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

		// ==================== 备份管理接口 (管理员专用) ====================
		// 备份功能仅限 admin/super_admin，用于设备迁移
		adminBackups := v1.Group("/admin/backups")
		adminBackups.Use(middleware.AuthMiddleware(jwtService))
		adminBackups.Use(middleware.RequireRoles("admin", "super_admin"))
		{
			adminBackups.GET("", handlers.Backup.List)
			adminBackups.POST("", handlers.Backup.Create)
			adminBackups.GET("/:id/download", handlers.Backup.Download)
			adminBackups.POST("/:id/verify", handlers.Backup.Verify)
			adminBackups.DELETE("/:id", handlers.Backup.Delete)
		}

		// 管理员设备恢复接口
		adminDevices := v1.Group("/admin/devices")
		adminDevices.Use(middleware.AuthMiddleware(jwtService))
		adminDevices.Use(middleware.RequireRoles("admin", "super_admin"))
		{
			adminDevices.GET("/:id/backups", handlers.Backup.GetDeviceBackups)
			adminDevices.POST("/:id/restore", handlers.Backup.Restore)
		}
	}

	// WebSocket 路由
	if wsHandler != nil {
		engine.GET("/ws/device/:id", wsHandler.HandleDeviceStream)
		engine.GET("/ws/agent", wsHandler.HandleAgentConnection)
		engine.GET("/ws/stats", wsHandler.HandleGetStats)
		engine.GET("/ws/notify", wsHandler.HandleUserNotify)
	}
}
