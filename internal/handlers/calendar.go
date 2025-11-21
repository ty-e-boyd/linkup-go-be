package handlers

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"linkup/internal/middleware"
	"linkup/internal/services"
)

type CalendarHandler struct {
	calendarService *services.CalendarService
}

func NewCalendarHandler(calendarSvc *services.CalendarService) *CalendarHandler {
	return &CalendarHandler{
		calendarService: calendarSvc,
	}
}

// ConnectGoogleCalendar initiates Google OAuth flow
// POST /api/v1/users/me/google-calendar/connect
func (h *CalendarHandler) ConnectGoogleCalendar(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	authURL := h.calendarService.GetAuthURL(userID)

	c.JSON(http.StatusOK, gin.H{
		"auth_url": authURL,
		"message":  "Open this URL to connect your Google Calendar",
	})
}

// GoogleOAuthCallback handles the OAuth callback from Google
// GET /api/v1/auth/google/callback?code=xyz&state=abc
func (h *CalendarHandler) GoogleOAuthCallback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	if code == "" || state == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing code or state parameter"})
		return
	}

	// Extract userID from state
	var userID uint
	if _, err := fmt.Sscanf(state, "%d", &userID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid state parameter"})
		return
	}

	// Exchange code for tokens
	err := h.calendarService.ExchangeCode(code, state, userID)
	if err != nil {
		switch err {
		case services.ErrInvalidOAuthState:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid OAuth state"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to connect calendar"})
		}
		return
	}

	// Redirect to dashboard with success message
	c.Redirect(http.StatusTemporaryRedirect, "http://localhost:5173/dashboard?calendar=connected")
}

// DisconnectGoogleCalendar removes calendar integration
// DELETE /api/v1/users/me/google-calendar
func (h *CalendarHandler) DisconnectGoogleCalendar(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	err := h.calendarService.DisconnectCalendar(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to disconnect calendar"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Google Calendar disconnected successfully"})
}

// GetCalendarStatus checks if calendar is connected
// GET /api/v1/users/me/google-calendar/status
func (h *CalendarHandler) GetCalendarStatus(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	connected, err := h.calendarService.IsCalendarConnected(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check calendar status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"connected": connected})
}
