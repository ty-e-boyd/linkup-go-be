package middleware

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"linkup/internal/services"
)

type TeamMiddleware struct {
	teamService *services.TeamService
}

func NewTeamMiddleware(teamSvc *services.TeamService) *TeamMiddleware {
	return &TeamMiddleware{
		teamService: teamSvc,
	}
}

// RequireTeamMember checks if the authenticated user is a member of the team
func (m *TeamMiddleware) RequireTeamMember() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := GetUserID(c)
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			c.Abort()
			return
		}

		teamIDParam := c.Param("id")
		teamID, err := strconv.ParseUint(teamIDParam, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
			c.Abort()
			return
		}

		if !m.teamService.IsTeamMember(uint(teamID), userID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "You are not a member of this team"})
			c.Abort()
			return
		}

		// Store team ID in context for handler use
		c.Set("team_id", uint(teamID))
		c.Next()
	}
}

// RequireTeamAdmin checks if the authenticated user is the admin of the team
func (m *TeamMiddleware) RequireTeamAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := GetUserID(c)
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			c.Abort()
			return
		}

		teamIDParam := c.Param("id")
		teamID, err := strconv.ParseUint(teamIDParam, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID"})
			c.Abort()
			return
		}

		if !m.teamService.IsTeamAdmin(uint(teamID), userID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Only team admin can perform this action"})
			c.Abort()
			return
		}

		// Store team ID in context for handler use
		c.Set("team_id", uint(teamID))
		c.Next()
	}
}

// GetTeamID retrieves the team ID from context
func GetTeamID(c *gin.Context) (uint, bool) {
	teamID, exists := c.Get("team_id")
	if !exists {
		return 0, false
	}

	id, ok := teamID.(uint)
	return id, ok
}
