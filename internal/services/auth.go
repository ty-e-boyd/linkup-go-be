package services

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"linkup/internal/models"
)

var (
	ErrUserNotFound         = errors.New("user not found")
	ErrInvalidToken         = errors.New("invalid or expired token")
	ErrInvalidCode          = errors.New("invalid or expired verification code")
	ErrEmailAlreadyExists   = errors.New("email already registered")
	ErrInvalidEmailFormat   = errors.New("invalid email format")
	ErrInvalidPhoneFormat   = errors.New("invalid phone format")
	ErrRateLimitExceeded    = errors.New("too many verification attempts, please try again later")
)

// EmailRegex validates email format
var EmailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// PhoneRegex validates E.164 phone format (+1234567890)
var PhoneRegex = regexp.MustCompile(`^\+[1-9]\d{1,14}$`)

type AuthService struct {
	db           *gorm.DB
	emailService *EmailService
	smsService   *SMSService
}

func NewAuthService(db *gorm.DB, emailSvc *EmailService, smsSvc *SMSService) *AuthService {
	return &AuthService{
		db:           db,
		emailService: emailSvc,
		smsService:   smsSvc,
	}
}

// RegisterRequest represents the registration request payload
type RegisterRequest struct {
	Name     string  `json:"name" binding:"required"`
	Email    string  `json:"email" binding:"required"`
	Phone    string  `json:"phone" binding:"required"`
	TeamName *string `json:"team_name"`
}

// Register creates a new user account and optionally a team
func (s *AuthService) Register(req RegisterRequest) (*models.User, error) {
	// Validate email format
	if !EmailRegex.MatchString(req.Email) {
		return nil, ErrInvalidEmailFormat
	}

	// Validate phone format
	if !PhoneRegex.MatchString(req.Phone) {
		return nil, ErrInvalidPhoneFormat
	}

	// Check if user already exists
	var existingUser models.User
	if err := s.db.Where("email = ?", req.Email).First(&existingUser).Error; err == nil {
		return nil, ErrEmailAlreadyExists
	}

	// Create user
	user := models.User{
		Name:          req.Name,
		Email:         req.Email,
		Phone:         req.Phone,
		EmailVerified: false,
		PhoneVerified: false,
	}

	// Start transaction
	tx := s.db.Begin()
	if err := tx.Create(&user).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	// Create team if team name provided
	if req.TeamName != nil && *req.TeamName != "" {
		team := models.Team{
			Name:    *req.TeamName,
			AdminID: user.ID,
		}
		if err := tx.Create(&team).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("failed to create team: %w", err)
		}

		// Add user as team member
		teamMember := models.TeamMember{
			TeamID: team.ID,
			UserID: user.ID,
		}
		if err := tx.Create(&teamMember).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("failed to add user to team: %w", err)
		}
	}

	// Generate and send magic link
	magicLink, err := s.CreateMagicLink(tx, user.ID, user.Email)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to create magic link: %w", err)
	}

	// Generate and send phone verification
	phoneVerification, err := s.CreatePhoneVerification(tx, user.ID, user.Phone)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to create phone verification: %w", err)
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Send email with magic link (outside transaction)
	s.emailService.SendMagicLink(user.Email, user.Name, magicLink.Token)

	// Send SMS with verification code (outside transaction)
	s.smsService.SendVerificationCode(user.Phone, phoneVerification.Code)

	return &user, nil
}

// CreateMagicLink generates a magic link token for passwordless auth
func (s *AuthService) CreateMagicLink(tx *gorm.DB, userID uint, email string) (*models.MagicLink, error) {
	magicLink := models.MagicLink{
		UserID: &userID,
		Email:  email,
		Token:  uuid.New().String(),
	}

	if err := tx.Create(&magicLink).Error; err != nil {
		return nil, err
	}

	return &magicLink, nil
}

// CreatePhoneVerification generates a phone verification code
func (s *AuthService) CreatePhoneVerification(tx *gorm.DB, userID uint, phone string) (*models.PhoneVerification, error) {
	verification := models.PhoneVerification{
		UserID: userID,
		Phone:  phone,
	}

	if err := tx.Create(&verification).Error; err != nil {
		return nil, err
	}

	return &verification, nil
}

// VerifyEmailWithToken validates a magic link token and creates a session
func (s *AuthService) VerifyEmailWithToken(token string) (*models.User, string, error) {
	var magicLink models.MagicLink
	if err := s.db.Where("token = ? AND used = ?", token, false).First(&magicLink).Error; err != nil {
		return nil, "", ErrInvalidToken
	}

	// Check if token expired
	if magicLink.IsExpired() {
		return nil, "", ErrInvalidToken
	}

	// Mark token as used
	magicLink.Used = true
	if err := s.db.Save(&magicLink).Error; err != nil {
		return nil, "", fmt.Errorf("failed to mark token as used: %w", err)
	}

	// Get user
	if magicLink.UserID == nil {
		return nil, "", ErrUserNotFound
	}

	var user models.User
	if err := s.db.First(&user, *magicLink.UserID).Error; err != nil {
		return nil, "", ErrUserNotFound
	}

	// Mark email as verified
	user.EmailVerified = true

	// Generate new session ID
	sessionID := uuid.New().String()
	user.LastSessionID = &sessionID

	if err := s.db.Save(&user).Error; err != nil {
		return nil, "", fmt.Errorf("failed to update user: %w", err)
	}

	return &user, sessionID, nil
}

// VerifyPhone validates a phone verification code
func (s *AuthService) VerifyPhone(userID uint, code string) (*models.User, error) {
	var verification models.PhoneVerification
	if err := s.db.Where("user_id = ? AND code = ? AND verified = ?", userID, code, false).
		Order("created_at DESC").
		First(&verification).Error; err != nil {
		return nil, ErrInvalidCode
	}

	// Check if code expired
	if verification.IsExpired() {
		return nil, ErrInvalidCode
	}

	// Mark as verified
	verification.Verified = true
	if err := s.db.Save(&verification).Error; err != nil {
		return nil, fmt.Errorf("failed to verify code: %w", err)
	}

	// Update user phone verification status
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	user.PhoneVerified = true
	if err := s.db.Save(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}

	return &user, nil
}

// ResendEmailVerification generates a new magic link and sends email
func (s *AuthService) ResendEmailVerification(email string) error {
	// Check rate limit (max 3 in last 10 minutes)
	var count int64
	tenMinutesAgo := time.Now().Add(-10 * time.Minute)
	s.db.Model(&models.MagicLink{}).
		Where("email = ? AND created_at > ?", email, tenMinutesAgo).
		Count(&count)

	if count >= 3 {
		return ErrRateLimitExceeded
	}

	var user models.User
	if err := s.db.Where("email = ?", email).First(&user).Error; err != nil {
		return ErrUserNotFound
	}

	// Create new magic link
	magicLink, err := s.CreateMagicLink(s.db, user.ID, user.Email)
	if err != nil {
		return fmt.Errorf("failed to create magic link: %w", err)
	}

	// Send email
	s.emailService.SendMagicLink(user.Email, user.Name, magicLink.Token)

	return nil
}

// ResendSMSVerification generates a new verification code and sends SMS
func (s *AuthService) ResendSMSVerification(userID uint) error {
	// Check rate limit (max 3 in last 10 minutes)
	var count int64
	tenMinutesAgo := time.Now().Add(-10 * time.Minute)
	s.db.Model(&models.PhoneVerification{}).
		Where("user_id = ? AND created_at > ?", userID, tenMinutesAgo).
		Count(&count)

	if count >= 3 {
		return ErrRateLimitExceeded
	}

	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return ErrUserNotFound
	}

	// Create new verification code
	verification, err := s.CreatePhoneVerification(s.db, user.ID, user.Phone)
	if err != nil {
		return fmt.Errorf("failed to create verification: %w", err)
	}

	// Send SMS
	s.smsService.SendVerificationCode(user.Phone, verification.Code)

	return nil
}

// Login generates a magic link for existing user
func (s *AuthService) Login(email string) error {
	var user models.User
	if err := s.db.Where("email = ?", email).First(&user).Error; err != nil {
		return ErrUserNotFound
	}

	// Create magic link
	magicLink, err := s.CreateMagicLink(s.db, user.ID, user.Email)
	if err != nil {
		return fmt.Errorf("failed to create magic link: %w", err)
	}

	// Send email
	s.emailService.SendMagicLink(user.Email, user.Name, magicLink.Token)

	return nil
}

// Logout invalidates the user's current session
func (s *AuthService) Logout(userID uint) error {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return ErrUserNotFound
	}

	// Clear session ID
	user.LastSessionID = nil
	if err := s.db.Save(&user).Error; err != nil {
		return fmt.Errorf("failed to logout user: %w", err)
	}

	return nil
}

// GetUserByID retrieves a user by ID
func (s *AuthService) GetUserByID(userID uint) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, ErrUserNotFound
	}
	return &user, nil
}

// ValidateSession checks if a session is valid for a user
func (s *AuthService) ValidateSession(userID uint, sessionID string) bool {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return false
	}

	// Check if session ID matches
	if user.LastSessionID == nil || *user.LastSessionID != sessionID {
		return false
	}

	return true
}
