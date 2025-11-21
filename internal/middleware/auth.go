package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"linkup/internal/services"
)

const (
	AuthHeaderKey     = "Authorization"
	AuthCookieKey     = "session_token"
	UserContextKey    = "user_id"
	SessionContextKey = "session_id"
)

type AuthMiddleware struct {
	jwtService  *services.JWTService
	authService *services.AuthService
}

func NewAuthMiddleware(jwtSvc *services.JWTService, authSvc *services.AuthService) *AuthMiddleware {
	return &AuthMiddleware{
		jwtService:  jwtSvc,
		authService: authSvc,
	}
}

// RequireAuth validates JWT token and enforces single session
func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Try to get token from Authorization header first
		token := m.extractTokenFromHeader(c)

		// If not in header, try cookie
		if token == "" {
			token, _ = c.Cookie(AuthCookieKey)
		}

		// If still not found, try query parameter (for WebSocket connections)
		if token == "" {
			token = c.Query("token")
		}

		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization required"})
			c.Abort()
			return
		}

		// Validate JWT token
		claims, err := m.jwtService.ValidateToken(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token"})
			c.Abort()
			return
		}

		// Validate session is still active and matches user's current session
		if !m.authService.ValidateSession(claims.UserID, claims.SessionID) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Session invalidated. Please log in again."})
			c.Abort()
			return
		}

		// Attach user and session info to context
		c.Set(UserContextKey, claims.UserID)
		c.Set(SessionContextKey, claims.SessionID)

		c.Next()
	}
}

// extractTokenFromHeader extracts JWT from Authorization header
func (m *AuthMiddleware) extractTokenFromHeader(c *gin.Context) string {
	authHeader := c.GetHeader(AuthHeaderKey)
	if authHeader == "" {
		return ""
	}

	// Expected format: "Bearer <token>"
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		return ""
	}

	return parts[1]
}

// GetUserID retrieves the authenticated user ID from context
func GetUserID(c *gin.Context) (uint, bool) {
	userID, exists := c.Get(UserContextKey)
	if !exists {
		return 0, false
	}

	id, ok := userID.(uint)
	return id, ok
}

// GetSessionID retrieves the session ID from context
func GetSessionID(c *gin.Context) (string, bool) {
	sessionID, exists := c.Get(SessionContextKey)
	if !exists {
		return "", false
	}

	id, ok := sessionID.(string)
	return id, ok
}
