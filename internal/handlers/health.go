package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"linkup/internal/models"
)

// HealthResponse represents the health check response
type HealthResponse struct {
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
	Database  string    `json:"database"`
}

// HealthCheck returns the health status of the API
func HealthCheck(c *gin.Context) {
	response := HealthResponse{
		Status:    "ok",
		Timestamp: time.Now(),
		Database:  "disconnected",
	}

	// Check database connection
	sqlDB, err := models.DB.DB()
	if err == nil {
		if err := sqlDB.Ping(); err == nil {
			response.Database = "connected"
		}
	}

	statusCode := http.StatusOK
	if response.Database == "disconnected" {
		response.Status = "degraded"
		statusCode = http.StatusServiceUnavailable
	}

	c.JSON(statusCode, response)
}
