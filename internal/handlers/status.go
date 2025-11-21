package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"linkup/internal/middleware"
	"linkup/internal/services"
	"linkup/internal/websocket"
)

type StatusHandler struct {
	statusService *services.StatusService
	wsHub         *websocket.Hub
}

func NewStatusHandler(statusSvc *services.StatusService, hub *websocket.Hub) *StatusHandler {
	return &StatusHandler{
		statusService: statusSvc,
		wsHub:         hub,
	}
}

// GetMyStatus returns the current user's status
// GET /api/v1/users/me/status
func (h *StatusHandler) GetMyStatus(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	status, err := h.statusService.GetUserStatus(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch status"})
		return
	}

	c.JSON(http.StatusOK, status)
}

// UpdateMyStatus updates the current user's status
// PUT /api/v1/users/me/status
func (h *StatusHandler) UpdateMyStatus(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req services.UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	status, err := h.statusService.UpdateUserStatus(userID, req)
	if err != nil {
		switch err {
		case services.ErrInvalidStatus:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid status. Must be one of: available, deep_work, dnd, remote, custom"})
		case services.ErrCustomStatusNoMessage:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Custom status requires a status message"})
		case services.ErrStatusUntilPast:
			c.JSON(http.StatusBadRequest, gin.H{"error": "status_until must be in the future"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update status"})
		}
		return
	}

	// Broadcast status change to all team members via WebSocket
	teamIDs, err := h.statusService.GetUserTeamIDs(userID)
	if err == nil && h.wsHub != nil {
		message := websocket.StatusUpdateMessage{
			Type:          "status_updated",
			UserID:        userID,
			Status:        string(status.Status),
			StatusMessage: status.StatusMessage,
		}
		h.wsHub.BroadcastToTeams(teamIDs, message)
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Status updated successfully",
		"status":  status,
	})
}

// GetTeamMemberStatuses returns statuses for all team members
// GET /api/v1/teams/:id/members/statuses
func (h *StatusHandler) GetTeamMemberStatuses(c *gin.Context) {
	teamIDParam := c.Param("id")
	teamID, err := strconv.ParseUint(teamIDParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
		return
	}

	// Note: Team membership check is handled by RequireTeamMember middleware

	statuses, err := h.statusService.GetTeamMemberStatuses(uint(teamID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch team statuses"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"statuses": statuses})
}
