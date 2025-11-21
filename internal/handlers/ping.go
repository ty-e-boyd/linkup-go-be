package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"linkup/internal/middleware"
	"linkup/internal/services"
)

type PingHandler struct {
	pingService *services.PingService
}

func NewPingHandler(pingSvc *services.PingService) *PingHandler {
	return &PingHandler{
		pingService: pingSvc,
	}
}

// CreatePings sends pings to multiple users
// POST /api/v1/pings
func (h *PingHandler) CreatePings(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req services.CreatePingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	results, err := h.pingService.CreatePings(userID, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create pings"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"results": results})
}

// ConfirmPing confirms a ping (accept)
// PUT /api/v1/pings/:id/confirm
func (h *PingHandler) ConfirmPing(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	pingIDParam := c.Param("id")
	pingID, err := strconv.ParseUint(pingIDParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ping ID"})
		return
	}

	err = h.pingService.ConfirmPing(uint(pingID), userID)
	if err != nil {
		switch err {
		case services.ErrPingNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "Ping not found"})
		case services.ErrNotPingRecipient:
			c.JSON(http.StatusForbidden, gin.H{"error": "You are not the recipient of this ping"})
		case services.ErrAlreadyResponded:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Ping already responded to"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to confirm ping"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Link Up confirmed!"})
}

// RejectPing rejects a ping
// PUT /api/v1/pings/:id/reject
func (h *PingHandler) RejectPing(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	pingIDParam := c.Param("id")
	pingID, err := strconv.ParseUint(pingIDParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ping ID"})
		return
	}

	var req struct {
		ResponseMessage *string `json:"response_message"`
	}
	c.ShouldBindJSON(&req)

	err = h.pingService.RejectPing(uint(pingID), userID, req.ResponseMessage)
	if err != nil {
		switch err {
		case services.ErrPingNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "Ping not found"})
		case services.ErrNotPingRecipient:
			c.JSON(http.StatusForbidden, gin.H{"error": "You are not the recipient of this ping"})
		case services.ErrAlreadyResponded:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Ping already responded to"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to reject ping"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Ping declined"})
}

// ClearLinkUp clears Link Up status
// POST /api/v1/pings/:id/clear-linkup
func (h *PingHandler) ClearLinkUp(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	pingIDParam := c.Param("id")
	pingID, err := strconv.ParseUint(pingIDParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ping ID"})
		return
	}

	err = h.pingService.ClearLinkUp(uint(pingID), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Link Up cleared"})
}

// GetActivePings returns all active pings for the user
// GET /api/v1/pings/active
func (h *PingHandler) GetActivePings(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	pings, err := h.pingService.GetActivePings(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch active pings"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"pings": pings})
}

// GetPingHistory returns paginated ping history
// GET /api/v1/pings?status=pending&type=received&page=1&limit=20
func (h *PingHandler) GetPingHistory(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	// Parse query parameters
	status := c.DefaultQuery("status", "")
	pingType := c.DefaultQuery("type", "")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	pings, total, err := h.pingService.GetPingHistory(userID, status, pingType, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch ping history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"pings": pings,
		"pagination": gin.H{
			"page":  page,
			"limit": limit,
			"total": total,
		},
	})
}
