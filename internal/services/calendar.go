package services

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
	"gorm.io/gorm"
	"linkup/internal/models"
)

var (
	ErrCalendarNotConnected = errors.New("google calendar not connected")
	ErrInvalidOAuthState    = errors.New("invalid OAuth state parameter")
)

type CalendarService struct {
	db            *gorm.DB
	oauth2Config  *oauth2.Config
	encryptionKey []byte
}

func NewCalendarService(db *gorm.DB, clientID, clientSecret, redirectURI, encryptionKey string) *CalendarService {
	config := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURI,
		Scopes: []string{
			calendar.CalendarReadonlyScope,
		},
		Endpoint: google.Endpoint,
	}

	return &CalendarService{
		db:            db,
		oauth2Config:  config,
		encryptionKey: []byte(encryptionKey),
	}
}

// AvailabilityResult represents the user's calendar availability
type AvailabilityResult struct {
	Available    bool       `json:"available"`
	NextFreeTime *time.Time `json:"next_free_time,omitempty"`
	Message      string     `json:"message,omitempty"`
}

// GetAuthURL generates the Google OAuth authorization URL
func (s *CalendarService) GetAuthURL(userID uint) string {
	// Use userID as state to verify in callback
	state := fmt.Sprintf("%d", userID)
	return s.oauth2Config.AuthCodeURL(state, oauth2.AccessTypeOffline)
}

// ExchangeCode exchanges the authorization code for tokens
func (s *CalendarService) ExchangeCode(code string, state string, userID uint) error {
	// Validate state matches userID (CSRF protection)
	expectedState := fmt.Sprintf("%d", userID)
	if state != expectedState {
		return ErrInvalidOAuthState
	}

	// Exchange code for token
	ctx := context.Background()
	token, err := s.oauth2Config.Exchange(ctx, code)
	if err != nil {
		return fmt.Errorf("failed to exchange code: %w", err)
	}

	// Encrypt tokens
	encryptedAccess, err := s.encrypt(token.AccessToken)
	if err != nil {
		return fmt.Errorf("failed to encrypt access token: %w", err)
	}

	encryptedRefresh, err := s.encrypt(token.RefreshToken)
	if err != nil {
		return fmt.Errorf("failed to encrypt refresh token: %w", err)
	}

	// Store encrypted tokens in database
	err = s.db.Model(&models.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"google_calendar_token":   encryptedAccess,
			"google_calendar_refresh": encryptedRefresh,
		}).Error

	if err != nil {
		return fmt.Errorf("failed to save tokens: %w", err)
	}

	return nil
}

// DisconnectCalendar removes calendar tokens
func (s *CalendarService) DisconnectCalendar(userID uint) error {
	return s.db.Model(&models.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"google_calendar_token":   nil,
			"google_calendar_refresh": nil,
		}).Error
}

// IsCalendarConnected checks if user has calendar connected
func (s *CalendarService) IsCalendarConnected(userID uint) (bool, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return false, err
	}

	return user.GoogleCalendarToken != nil && *user.GoogleCalendarToken != "", nil
}

// CheckUserAvailability checks if user is available based on their calendar
func (s *CalendarService) CheckUserAvailability(userID uint) (*AvailabilityResult, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	// If no calendar connected, user is always available
	if user.GoogleCalendarToken == nil || *user.GoogleCalendarToken == "" {
		return &AvailabilityResult{
			Available: true,
			Message:   "No calendar connected",
		}, nil
	}

	// Decrypt tokens
	accessToken, err := s.decrypt(*user.GoogleCalendarToken)
	if err != nil {
		// If decryption fails, treat as available (graceful degradation)
		return &AvailabilityResult{Available: true}, nil
	}

	var refreshToken string
	if user.GoogleCalendarRefresh != nil {
		refreshToken, _ = s.decrypt(*user.GoogleCalendarRefresh)
	}

	// Create OAuth2 token
	token := &oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
	}

	// Create calendar client
	ctx := context.Background()
	client := s.oauth2Config.Client(ctx, token)
	calendarService, err := calendar.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		// If client creation fails, treat as available
		return &AvailabilityResult{Available: true}, nil
	}

	// Check if token was refreshed
	if token.AccessToken != accessToken {
		// Save new access token
		encryptedAccess, _ := s.encrypt(token.AccessToken)
		s.db.Model(&models.User{}).
			Where("id = ?", userID).
			Update("google_calendar_token", encryptedAccess)
	}

	// Query freebusy for current time
	now := time.Now()
	checkEnd := now.Add(5 * time.Minute) // Check next 5 minutes

	freebusyRequest := &calendar.FreeBusyRequest{
		TimeMin: now.Format(time.RFC3339),
		TimeMax: checkEnd.Format(time.RFC3339),
		Items: []*calendar.FreeBusyRequestItem{
			{Id: "primary"},
		},
	}

	freebusyResponse, err := calendarService.Freebusy.Query(freebusyRequest).Do()
	if err != nil {
		// If API call fails, treat as available (graceful degradation)
		return &AvailabilityResult{Available: true}, nil
	}

	// Check if user has busy events
	calendar, ok := freebusyResponse.Calendars["primary"]
	if !ok || len(calendar.Busy) == 0 {
		return &AvailabilityResult{
			Available: true,
			Message:   "No meetings scheduled",
		}, nil
	}

	// User is busy, find next free time
	busyPeriod := calendar.Busy[0]
	busyEnd, err := time.Parse(time.RFC3339, busyPeriod.End)
	if err != nil {
		return &AvailabilityResult{Available: false}, nil
	}

	return &AvailabilityResult{
		Available:    false,
		NextFreeTime: &busyEnd,
		Message:      fmt.Sprintf("In meeting until %s", busyEnd.Format("3:04pm")),
	}, nil
}

// encrypt encrypts a string using AES-GCM
func (s *CalendarService) encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(s.encryptionKey)
	if err != nil {
		return "", err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, aesGCM.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := aesGCM.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decrypt decrypts a string using AES-GCM
func (s *CalendarService) decrypt(ciphertext string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(s.encryptionKey)
	if err != nil {
		return "", err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := aesGCM.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("ciphertext too short")
	}

	nonce, ciphertextBytes := data[:nonceSize], data[nonceSize:]
	plaintext, err := aesGCM.Open(nil, nonce, ciphertextBytes, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}
