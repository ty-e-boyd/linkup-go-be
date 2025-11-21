package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"linkup/config"
	"linkup/internal/handlers"
	"linkup/internal/models"
	"linkup/internal/services"
	"linkup/internal/workers"
)

func main() {
	// Load configuration
	cfg := config.Load()
	log.Printf("Starting Linkup server in %s mode", cfg.Environment)

	// Initialize database
	if err := models.InitDB(cfg.DatabaseURL, cfg.Environment); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer func() {
		if err := models.CloseDB(); err != nil {
			log.Printf("Error closing database: %v", err)
		}
	}()

	// Setup router
	router := handlers.SetupRouter(cfg)

	// Initialize services for workers
	db := models.GetDB()
	statusService := services.NewStatusService(db)
	calendarService := services.NewCalendarService(db, cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURI, cfg.EncryptionKey)
	smsService := services.NewSMSService(cfg.TwilioAccountSID, cfg.TwilioAuthToken, cfg.TwilioPhoneNumber)
	pingService := services.NewPingService(db, statusService, calendarService, nil, smsService)

	// Start background workers
	statusWorker := workers.NewStatusResetWorker(statusService)
	statusWorker.Start()
	defer statusWorker.Stop()

	pingWorker := workers.NewPingWorker(pingService)
	pingWorker.Start()
	defer pingWorker.Stop()

	linkUpWorker := workers.NewLinkUpWorker(pingService)
	linkUpWorker.Start()
	defer linkUpWorker.Stop()

	// Configure HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.ServerPort),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		log.Printf("Server listening on port %s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shutdown the server
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	// Graceful shutdown with 5 second timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited")
}
