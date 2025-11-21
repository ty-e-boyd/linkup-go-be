package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"linkup/internal/middleware"
	"linkup/internal/services"
)

type TeamHandler struct {
	teamService *services.TeamService
}

func NewTeamHandler(teamSvc *services.TeamService) *TeamHandler {
	return &TeamHandler{
		teamService: teamSvc,
	}
}

// CreateTeam creates a new team with the user as admin
// POST /api/v1/teams
func (h *TeamHandler) CreateTeam(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req services.CreateTeamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	team, err := h.teamService.CreateTeam(userID, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create team"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Team created successfully",
		"team": gin.H{
			"id":       team.ID,
			"name":     team.Name,
			"icon_url": team.IconURL,
			"admin_id": team.AdminID,
		},
	})
}

// GetUserTeams returns all teams the user is a member of
// GET /api/v1/teams
func (h *TeamHandler) GetUserTeams(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	teams, err := h.teamService.GetUserTeams(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch teams"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"teams": teams})
}

// GetTeamDetails returns team with all member details
// GET /api/v1/teams/:id
func (h *TeamHandler) GetTeamDetails(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	teamIDParam := c.Param("id")
	teamID, err := strconv.ParseUint(teamIDParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
		return
	}

	team, err := h.teamService.GetTeamDetails(uint(teamID), userID)
	if err != nil {
		switch err {
		case services.ErrNotTeamMember:
			c.JSON(http.StatusForbidden, gin.H{"error": "You are not a member of this team"})
		case services.ErrTeamNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "Team not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch team details"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"team": team})
}

// UpdateTeam updates team details (admin only)
// PUT /api/v1/teams/:id
func (h *TeamHandler) UpdateTeam(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	teamID, exists := middleware.GetTeamID(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
		return
	}

	var req services.UpdateTeamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	team, err := h.teamService.UpdateTeam(teamID, userID, req)
	if err != nil {
		switch err {
		case services.ErrNotTeamAdmin:
			c.JSON(http.StatusForbidden, gin.H{"error": "Only team admin can update team details"})
		case services.ErrTeamNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "Team not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update team"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Team updated successfully",
		"team": gin.H{
			"id":       team.ID,
			"name":     team.Name,
			"icon_url": team.IconURL,
			"admin_id": team.AdminID,
		},
	})
}

// InviteMember creates an invite and sends email (admin only)
// POST /api/v1/teams/:id/invite
func (h *TeamHandler) InviteMember(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	teamID, exists := middleware.GetTeamID(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
		return
	}

	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Valid email required"})
		return
	}

	invite, err := h.teamService.InviteMember(teamID, userID, req.Email)
	if err != nil {
		switch err {
		case services.ErrNotTeamAdmin:
			c.JSON(http.StatusForbidden, gin.H{"error": "Only team admin can invite members"})
		case services.ErrTeamNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "Team not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Invitation sent successfully",
		"invite": gin.H{
			"email":      invite.Email,
			"expires_at": invite.ExpiresAt,
		},
	})
}

// GenerateInviteLink generates a shareable invite link for team (admin only)
// POST /api/v1/teams/:id/invite-link
func (h *TeamHandler) GenerateInviteLink(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	teamID, exists := middleware.GetTeamID(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
		return
	}

	// Use generic email for link-based invites
	invite, err := h.teamService.InviteMember(teamID, userID, "invite@linkup.local")
	if err != nil {
		switch err {
		case services.ErrNotTeamAdmin:
			c.JSON(http.StatusForbidden, gin.H{"error": "Only team admin can generate invite links"})
		case services.ErrTeamNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "Team not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token":      invite.Token,
		"expires_at": invite.ExpiresAt,
	})
}

// JoinTeam processes team invitation
// POST /api/v1/teams/join?token=xyz
func (h *TeamHandler) JoinTeam(c *gin.Context) {
	token := c.Query("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invitation token required"})
		return
	}

	// Get user ID if logged in (optional)
	userID, _ := middleware.GetUserID(c)
	var userIDPtr *uint
	if userID != 0 {
		userIDPtr = &userID
	}

	team, requiresAuth, err := h.teamService.JoinTeamWithToken(token, userIDPtr)
	if err != nil {
		switch err {
		case services.ErrInvalidInvite:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired invitation"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process invitation"})
		}
		return
	}

	// If user needs to authenticate first
	if requiresAuth {
		invite, _ := h.teamService.GetInviteByToken(token)
		c.JSON(http.StatusOK, gin.H{
			"requires_auth": true,
			"team_name":     team.Name,
			"email":         invite.Email,
			"token":         token,
			"message":       "Please log in or sign up to join this team",
		})
		return
	}

	// User was added to team successfully
	c.JSON(http.StatusOK, gin.H{
		"message": "Successfully joined team",
		"team": gin.H{
			"id":       team.ID,
			"name":     team.Name,
			"icon_url": team.IconURL,
		},
	})
}

// RemoveMember removes a user from team (admin only)
// DELETE /api/v1/teams/:id/members/:userId
func (h *TeamHandler) RemoveMember(c *gin.Context) {
	adminID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	teamID, exists := middleware.GetTeamID(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
		return
	}

	userIDParam := c.Param("userId")
	userID, err := strconv.ParseUint(userIDParam, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	err = h.teamService.RemoveMember(teamID, adminID, uint(userID))
	if err != nil {
		switch err {
		case services.ErrNotTeamAdmin:
			c.JSON(http.StatusForbidden, gin.H{"error": "Only team admin can remove members"})
		case services.ErrCannotRemoveSelf:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Admin cannot remove themselves from team"})
		case services.ErrNotTeamMember:
			c.JSON(http.StatusNotFound, gin.H{"error": "User is not a team member"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove member"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Member removed successfully"})
}

// TransferAdmin transfers admin rights to another team member
// POST /api/v1/teams/:id/transfer-admin
func (h *TeamHandler) TransferAdmin(c *gin.Context) {
	currentAdminID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	teamID, exists := middleware.GetTeamID(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
		return
	}

	var req struct {
		NewAdminID uint `json:"new_admin_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "New admin ID required"})
		return
	}

	team, err := h.teamService.TransferAdmin(teamID, currentAdminID, req.NewAdminID)
	if err != nil {
		switch err {
		case services.ErrNotTeamAdmin:
			c.JSON(http.StatusForbidden, gin.H{"error": "Only team admin can transfer admin rights"})
		case services.ErrNewAdminNotMember:
			c.JSON(http.StatusBadRequest, gin.H{"error": "New admin must be a team member"})
		case services.ErrTeamNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "Team not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to transfer admin rights"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Admin rights transferred successfully",
		"team": gin.H{
			"id":       team.ID,
			"name":     team.Name,
			"admin_id": team.AdminID,
		},
	})
}
