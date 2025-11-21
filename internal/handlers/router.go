package handlers

import (
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"linkup/config"
	"linkup/internal/middleware"
	"linkup/internal/models"
	"linkup/internal/services"
	"linkup/internal/websocket"
)

// SetupRouter configures and returns the Gin router
func SetupRouter(cfg *config.Config) *gin.Engine {
	// Set Gin mode based on environment
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.Default()

	// Configure CORS for local development
	corsConfig := cors.Config{
		AllowOrigins:     []string{"http://localhost:5173", "http://localhost:3000"}, // SvelteKit dev servers
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * 3600, // 12 hours
	}

	if cfg.Environment == "production" {
		// Update allowed origins for production
		corsConfig.AllowOrigins = []string{"https://yourdomain.com"}
	}

	router.Use(cors.New(corsConfig))

	// Initialize database connection
	db := models.GetDB()

	// Initialize WebSocket hub
	wsHub := websocket.NewHub(db)
	go wsHub.Run()

	// Initialize services
	emailService := services.NewEmailService(cfg.FrontendURL)
	smsService := services.NewSMSService(cfg.TwilioAccountSID, cfg.TwilioAuthToken, cfg.TwilioPhoneNumber)
	webPushService := services.NewWebPushService(cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject)
	jwtService := services.NewJWTService(cfg.JWTSecret)
	authService := services.NewAuthService(db, emailService, smsService)
	teamService := services.NewTeamService(db, emailService)
	statusService := services.NewStatusService(db)
	statusService.SetWebSocketHub(wsHub) // Enable WebSocket broadcasting
	calendarService := services.NewCalendarService(db, cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURI, cfg.EncryptionKey)
	notificationService := services.NewNotificationService(db, wsHub, smsService, webPushService, authService, cfg.FrontendURL)
	pingService := services.NewPingService(db, statusService, calendarService, wsHub, smsService)

	// Initialize handlers
	authHandler := NewAuthHandler(authService, jwtService)
	teamHandler := NewTeamHandler(teamService)
	statusHandler := NewStatusHandler(statusService, wsHub)
	calendarHandler := NewCalendarHandler(calendarService)
	pingHandler := NewPingHandler(pingService)
	notificationHandler := NewNotificationHandler(notificationService)

	// Initialize middleware
	authMiddleware := middleware.NewAuthMiddleware(jwtService, authService)
	teamMiddleware := middleware.NewTeamMiddleware(teamService)

	// Health check endpoint
	router.GET("/health", HealthCheck)

	// API v1 routes
	v1 := router.Group("/api/v1")
	{
		// Public authentication routes
		auth := v1.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.GET("/verify-email", authHandler.VerifyEmail)
			auth.POST("/login", authHandler.Login)
			auth.POST("/resend-email", authHandler.ResendEmail)

			// Google OAuth callback (public)
			auth.GET("/google/callback", calendarHandler.GoogleOAuthCallback)
		}

		// Protected authentication routes (require auth)
		authProtected := v1.Group("/auth")
		authProtected.Use(authMiddleware.RequireAuth())
		{
			authProtected.POST("/verify-phone", authHandler.VerifyPhone)
			authProtected.POST("/resend-sms", authHandler.ResendSMS)
			authProtected.POST("/logout", authHandler.Logout)
			authProtected.GET("/me", authHandler.GetMe)
		}

		// User routes
		users := v1.Group("/users")
		users.Use(authMiddleware.RequireAuth())
		{
			// Status routes
			users.GET("/me/status", statusHandler.GetMyStatus)
			users.PUT("/me/status", statusHandler.UpdateMyStatus)

			// Google Calendar routes
			users.POST("/me/google-calendar/connect", calendarHandler.ConnectGoogleCalendar)
			users.DELETE("/me/google-calendar", calendarHandler.DisconnectGoogleCalendar)
			users.GET("/me/google-calendar/status", calendarHandler.GetCalendarStatus)

			// Notification settings routes
			users.GET("/me/notification-settings", notificationHandler.GetNotificationSettings)
			users.PUT("/me/notification-settings", notificationHandler.UpdateNotificationSettings)

			// Web Push subscription routes
			users.POST("/me/web-push/subscribe", notificationHandler.SubscribeWebPush)
			users.DELETE("/me/web-push/unsubscribe", notificationHandler.UnsubscribeWebPush)
		}

		// Public web push VAPID key endpoint
		v1.GET("/web-push/vapid-public-key", notificationHandler.GetVAPIDPublicKey)

		// Team routes
		teams := v1.Group("/teams")
		teams.Use(authMiddleware.RequireAuth())
		{
			teams.POST("", teamHandler.CreateTeam)
			teams.GET("", teamHandler.GetUserTeams)
			teams.GET("/:id", teamHandler.GetTeamDetails)
			teams.GET("/:id/members/statuses", teamMiddleware.RequireTeamMember(), statusHandler.GetTeamMemberStatuses)

			// Admin-only routes
			teams.PUT("/:id", teamMiddleware.RequireTeamAdmin(), teamHandler.UpdateTeam)
			teams.POST("/:id/invite", teamMiddleware.RequireTeamAdmin(), teamHandler.InviteMember)
			teams.POST("/:id/invite-link", teamMiddleware.RequireTeamAdmin(), teamHandler.GenerateInviteLink)
			teams.DELETE("/:id/members/:userId", teamMiddleware.RequireTeamAdmin(), teamHandler.RemoveMember)
			teams.POST("/:id/transfer-admin", teamMiddleware.RequireTeamAdmin(), teamHandler.TransferAdmin)
		}

		// Public team join endpoint (no auth required initially)
		v1.POST("/teams/join", teamHandler.JoinTeam)

		// Ping routes
		pings := v1.Group("/pings")
		pings.Use(authMiddleware.RequireAuth())
		{
			pings.POST("", pingHandler.CreatePings)
			pings.GET("/active", pingHandler.GetActivePings)
			pings.GET("", pingHandler.GetPingHistory)
			pings.PUT("/:id/confirm", pingHandler.ConfirmPing)
			pings.PUT("/:id/reject", pingHandler.RejectPing)
			pings.POST("/:id/clear-linkup", pingHandler.ClearLinkUp)
		}
	}

	// WebSocket endpoint
	router.GET("/ws", authMiddleware.RequireAuth(), websocket.HandleWebSocket(wsHub))

	return router
}
