package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"linkup/internal/middleware"
	"linkup/internal/services"
)

type AuthHandler struct {
	authService *services.AuthService
	jwtService  *services.JWTService
}

func NewAuthHandler(authSvc *services.AuthService, jwtSvc *services.JWTService) *AuthHandler {
	return &AuthHandler{
		authService: authSvc,
		jwtService:  jwtSvc,
	}
}

// Register handles user registration
// POST /api/auth/register
func (h *AuthHandler) Register(c *gin.Context) {
	var req services.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user, err := h.authService.Register(req)
	if err != nil {
		switch err {
		case services.ErrEmailAlreadyExists:
			c.JSON(http.StatusConflict, gin.H{"error": "Email already registered"})
		case services.ErrInvalidEmailFormat:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid email format"})
		case services.ErrInvalidPhoneFormat:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid phone format. Use E.164 format (e.g., +15551234567)"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create account"})
		}
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Account created successfully. Please check your email and phone for verification.",
		"user": gin.H{
			"id":              user.ID,
			"name":            user.Name,
			"email":           user.Email,
			"email_verified":  user.EmailVerified,
			"phone_verified":  user.PhoneVerified,
		},
	})
}

// VerifyEmail handles email verification via magic link
// GET /api/auth/verify-email?token=xyz
func (h *AuthHandler) VerifyEmail(c *gin.Context) {
	token := c.Query("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Token required"})
		return
	}

	user, sessionID, err := h.authService.VerifyEmailWithToken(token)
	if err != nil {
		switch err {
		case services.ErrInvalidToken:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired verification link"})
		case services.ErrUserNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to verify email"})
		}
		return
	}

	// Generate JWT token
	jwtToken, err := h.jwtService.GenerateToken(user.ID, sessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create session"})
		return
	}

	// Set session cookie (7 days)
	c.SetCookie(
		middleware.AuthCookieKey,
		jwtToken,
		7*24*60*60, // 7 days in seconds
		"/",
		"",
		false, // Set to true in production with HTTPS
		true,  // HttpOnly
	)

	c.JSON(http.StatusOK, gin.H{
		"message": "Email verified successfully",
		"token":   jwtToken,
		"user": gin.H{
			"id":             user.ID,
			"name":           user.Name,
			"email":          user.Email,
			"email_verified": user.EmailVerified,
			"phone_verified": user.PhoneVerified,
		},
	})
}

// VerifyPhone handles phone verification via SMS code
// POST /api/auth/verify-phone
func (h *AuthHandler) VerifyPhone(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Verification code required"})
		return
	}

	user, err := h.authService.VerifyPhone(userID, req.Code)
	if err != nil {
		switch err {
		case services.ErrInvalidCode:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired verification code"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to verify phone"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Phone verified successfully",
		"user": gin.H{
			"id":             user.ID,
			"name":           user.Name,
			"email":          user.Email,
			"phone":          user.Phone,
			"email_verified": user.EmailVerified,
			"phone_verified": user.PhoneVerified,
			"current_status": user.CurrentStatus,
			"status_message": user.StatusMessage,
		},
	})
}

// ResendEmail resends the email verification link
// POST /api/auth/resend-email
func (h *AuthHandler) ResendEmail(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Valid email required"})
		return
	}

	err := h.authService.ResendEmailVerification(req.Email)
	if err != nil {
		switch err {
		case services.ErrUserNotFound:
			// Don't reveal if user exists for security
			c.JSON(http.StatusOK, gin.H{"message": "If the email exists, a verification link has been sent"})
		case services.ErrRateLimitExceeded:
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests. Please try again in 10 minutes."})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to resend verification"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Verification email sent"})
}

// ResendSMS resends the phone verification code
// POST /api/auth/resend-sms
func (h *AuthHandler) ResendSMS(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	err := h.authService.ResendSMSVerification(userID)
	if err != nil {
		switch err {
		case services.ErrRateLimitExceeded:
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests. Please try again in 10 minutes."})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to resend verification code"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Verification code sent"})
}

// Login generates a magic link for existing users
// POST /api/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Valid email required"})
		return
	}

	err := h.authService.Login(req.Email)
	if err != nil {
		// Don't reveal if user exists for security
		c.JSON(http.StatusOK, gin.H{"message": "If the email exists, a magic link has been sent"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Magic link sent to your email"})
}

// Logout invalidates the current session
// POST /api/auth/logout
func (h *AuthHandler) Logout(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	err := h.authService.Logout(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to logout"})
		return
	}

	// Clear session cookie
	c.SetCookie(
		middleware.AuthCookieKey,
		"",
		-1, // Expire immediately
		"/",
		"",
		false,
		true,
	)

	c.JSON(http.StatusOK, gin.H{"message": "Logged out successfully"})
}

// GetMe returns the current authenticated user's info
// GET /api/auth/me
func (h *AuthHandler) GetMe(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	user, err := h.authService.GetUserByID(userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":             user.ID,
			"name":           user.Name,
			"email":          user.Email,
			"phone":          user.Phone,
			"email_verified": user.EmailVerified,
			"phone_verified": user.PhoneVerified,
			"current_status": user.CurrentStatus,
			"status_message": user.StatusMessage,
			"status_until":   user.StatusUntil,
			"created_at":     user.CreatedAt,
		},
	})
}
