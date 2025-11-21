package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"linkup/internal/middleware"
	"linkup/internal/services"
)

type NotificationHandler struct {
	notificationService *services.NotificationService
}

func NewNotificationHandler(notifSvc *services.NotificationService) *NotificationHandler {
	return &NotificationHandler{
		notificationService: notifSvc,
	}
}

// GetNotificationSettings returns user's notification preferences
// GET /api/v1/users/me/notification-settings
func (h *NotificationHandler) GetNotificationSettings(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	settings, err := h.notificationService.GetNotificationSettings(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch notification settings"})
		return
	}

	c.JSON(http.StatusOK, settings)
}

// UpdateNotificationSettings updates user's notification preferences
// PUT /api/v1/users/me/notification-settings
func (h *NotificationHandler) UpdateNotificationSettings(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req map[string]bool
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	settings, err := h.notificationService.UpdateNotificationSettings(userID, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update notification settings"})
		return
	}

	c.JSON(http.StatusOK, settings)
}

// SubscribeWebPush subscribes to web push notifications
// POST /api/v1/users/me/web-push/subscribe
func (h *NotificationHandler) SubscribeWebPush(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req struct {
		Subscription struct {
			Endpoint string `json:"endpoint" binding:"required"`
			Keys     struct {
				P256dh string `json:"p256dh" binding:"required"`
				Auth   string `json:"auth" binding:"required"`
			} `json:"keys" binding:"required"`
		} `json:"subscription" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := h.notificationService.SubscribeWebPush(
		userID,
		req.Subscription.Endpoint,
		req.Subscription.Keys.P256dh,
		req.Subscription.Keys.Auth,
	)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to subscribe to web push"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Successfully subscribed to web push notifications"})
}

// UnsubscribeWebPush unsubscribes from web push notifications
// DELETE /api/v1/users/me/web-push/unsubscribe
func (h *NotificationHandler) UnsubscribeWebPush(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req struct {
		Endpoint string `json:"endpoint" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := h.notificationService.UnsubscribeWebPush(userID, req.Endpoint)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to unsubscribe from web push"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Successfully unsubscribed from web push notifications"})
}

// GetVAPIDPublicKey returns the VAPID public key for client-side subscription
// GET /api/v1/web-push/vapid-public-key
func (h *NotificationHandler) GetVAPIDPublicKey(c *gin.Context) {
	// This endpoint can be public as VAPID public key is meant to be shared
	c.JSON(http.StatusOK, gin.H{
		"vapid_public_key": h.notificationService.GetVAPIDPublicKey(),
	})
}
