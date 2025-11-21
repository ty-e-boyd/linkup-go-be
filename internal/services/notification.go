package services

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"sync"
	"time"

	"gorm.io/gorm"
	"linkup/internal/models"
	"linkup/internal/websocket"
)

// NotificationType represents different types of notifications
type NotificationType string

const (
	NotifyPingReceived NotificationType = "ping_received"
	NotifyPingAccepted NotificationType = "ping_accepted"
	NotifyPingRejected NotificationType = "ping_rejected"
	NotifyPingExpired  NotificationType = "ping_expired"
	NotifyRePing       NotificationType = "re_ping"
	NotifyLinkUp       NotificationType = "link_up"
	NotifyStatusChange NotificationType = "status_change"
)

// NotificationService handles all notification delivery
type NotificationService struct {
	db              *gorm.DB
	wsHub           *websocket.Hub
	smsService      *SMSService
	webPushService  *WebPushService
	authService     *AuthService
	frontendURL     string

	// SMS batching
	smsBatches      map[uint]*SMSBatch
	smsBatchesMutex sync.RWMutex
}

// SMSBatch tracks batched notifications for a user
type SMSBatch struct {
	UserID      uint
	PingIDs     []uint
	FromUsers   []string
	Timer       *time.Timer
	MagicToken  string
}

// NotificationPayload contains notification data
type NotificationPayload struct {
	Type    NotificationType       `json:"type"`
	Data    map[string]interface{} `json:"data"`
	Title   string                 `json:"title"`
	Body    string                 `json:"body"`
	URL     string                 `json:"url"`
}

func NewNotificationService(db *gorm.DB, wsHub *websocket.Hub, smsSvc *SMSService, webPushSvc *WebPushService, authSvc *AuthService, frontendURL string) *NotificationService {
	return &NotificationService{
		db:             db,
		wsHub:          wsHub,
		smsService:     smsSvc,
		webPushService: webPushSvc,
		authService:    authSvc,
		frontendURL:    frontendURL,
		smsBatches:     make(map[uint]*SMSBatch),
	}
}

// SendNotification routes notification based on user preferences and online status
func (s *NotificationService) SendNotification(userID uint, notifType NotificationType, payload NotificationPayload) error {
	// Check notification preferences
	if !s.shouldSendNotification(userID, notifType) {
		return nil
	}

	// Get user for phone number
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return fmt.Errorf("user not found: %w", err)
	}

	// Check if user is online
	isOnline := s.wsHub != nil && s.wsHub.IsUserOnline(userID)

	if isOnline {
		// User is online - send via WebSocket and web push (backup)
		s.sendWebSocket(userID, payload)
		s.sendWebPush(userID, payload)
	} else {
		// User is offline - send SMS
		if user.PhoneVerified {
			s.sendSMSNotification(userID, user.Phone, notifType, payload)
		}
	}

	return nil
}

// shouldSendNotification checks if notification should be sent based on user preferences
func (s *NotificationService) shouldSendNotification(userID uint, notifType NotificationType) bool {
	var settings models.NotificationSettings
	err := s.db.Where("user_id = ?", userID).First(&settings).Error

	if err != nil {
		// No settings found - create default settings
		settings = models.NotificationSettings{
			UserID:               userID,
			NotifyOnPingReceived: true,
			NotifyOnPingAccepted: true,
			NotifyOnPingRejected: false,
			NotifyOnPingExpired:  false,
			NotifyOnReping:       false,
			NotifyOnStatusChange: false,
		}
		s.db.Create(&settings)
	}

	switch notifType {
	case NotifyPingReceived:
		return settings.NotifyOnPingReceived
	case NotifyPingAccepted:
		return settings.NotifyOnPingAccepted
	case NotifyPingRejected:
		return settings.NotifyOnPingRejected
	case NotifyPingExpired:
		return settings.NotifyOnPingExpired
	case NotifyRePing:
		return settings.NotifyOnReping
	case NotifyStatusChange:
		return settings.NotifyOnStatusChange
	default:
		return true
	}
}

// sendWebSocket sends notification via WebSocket
func (s *NotificationService) sendWebSocket(userID uint, payload NotificationPayload) {
	if s.wsHub == nil {
		return
	}

	message := map[string]interface{}{
		"type":  payload.Type,
		"title": payload.Title,
		"body":  payload.Body,
		"data":  payload.Data,
		"url":   payload.URL,
	}

	s.wsHub.SendToUser(userID, message)
}

// sendWebPush sends notification via web push
func (s *NotificationService) sendWebPush(userID uint, payload NotificationPayload) {
	if s.webPushService == nil {
		return
	}

	// Get all active subscriptions for user
	var subscriptions []models.WebPushSubscription
	s.db.Where("user_id = ? AND active = ?", userID, true).Find(&subscriptions)

	for _, sub := range subscriptions {
		err := s.webPushService.SendPush(sub, payload.Title, payload.Body, payload.Data)
		if err != nil {
			// Subscription might be expired - mark as inactive
			log.Printf("Web push failed for subscription %d: %v", sub.ID, err)
			s.db.Model(&sub).Update("active", false)
		}
	}
}

// sendSMSNotification handles SMS with batching
func (s *NotificationService) sendSMSNotification(userID uint, phone string, notifType NotificationType, payload NotificationPayload) {
	if s.smsService == nil {
		return
	}

	// Only batch ping notifications
	if notifType == NotifyPingReceived || notifType == NotifyRePing {
		s.batchPingSMS(userID, phone, payload)
		return
	}

	// Send non-ping notifications immediately
	magicToken := s.generateMagicToken(userID)
	message := s.formatSMSMessage(notifType, payload, magicToken, 1)
	s.smsService.SendSMS(phone, message)
}

// batchPingSMS batches multiple ping notifications into one SMS
func (s *NotificationService) batchPingSMS(userID uint, phone string, payload NotificationPayload) {
	s.smsBatchesMutex.Lock()
	defer s.smsBatchesMutex.Unlock()

	batch, exists := s.smsBatches[userID]

	if !exists {
		// Create new batch
		magicToken := s.generateMagicToken(userID)
		batch = &SMSBatch{
			UserID:     userID,
			PingIDs:    []uint{},
			FromUsers:  []string{},
			MagicToken: magicToken,
		}
		s.smsBatches[userID] = batch

		// Set timer to send batch after 30 seconds
		batch.Timer = time.AfterFunc(30*time.Second, func() {
			s.sendBatchedSMS(userID, phone)
		})
	}

	// Add to batch
	if pingID, ok := payload.Data["ping_id"].(uint); ok {
		batch.PingIDs = append(batch.PingIDs, pingID)
	}
	if fromUser, ok := payload.Data["from_user"].(string); ok {
		batch.FromUsers = append(batch.FromUsers, fromUser)
	}
}

// sendBatchedSMS sends accumulated pings as single SMS
func (s *NotificationService) sendBatchedSMS(userID uint, phone string) {
	s.smsBatchesMutex.Lock()
	batch, exists := s.smsBatches[userID]
	if !exists {
		s.smsBatchesMutex.Unlock()
		return
	}
	delete(s.smsBatches, userID)
	s.smsBatchesMutex.Unlock()

	if len(batch.PingIDs) == 0 {
		return
	}

	// Format message with count
	var message string
	loginURL := fmt.Sprintf("%s/login?token=%s", s.frontendURL, batch.MagicToken)

	if len(batch.PingIDs) == 1 {
		message = fmt.Sprintf("You have 1 ping from %s. Tap to view: %s", batch.FromUsers[0], loginURL)
	} else {
		message = fmt.Sprintf("You have %d pings waiting. Tap to view: %s", len(batch.PingIDs), loginURL)
	}

	s.smsService.SendSMS(phone, message)
}

// generateMagicToken creates a short-lived token for SMS magic links
func (s *NotificationService) generateMagicToken(userID uint) string {
	// Get user email for magic link
	var user models.User
	s.db.First(&user, userID)

	// Generate random token
	b := make([]byte, 32)
	rand.Read(b)
	token := base64.URLEncoding.EncodeToString(b)

	// Store token in magic_links table (15 minute expiry, single use)
	userIDPtr := &userID
	magicLink := models.MagicLink{
		UserID:    userIDPtr,
		Email:     user.Email,
		Token:     token,
		ExpiresAt: time.Now().Add(15 * time.Minute),
		Used:      false,
	}
	s.db.Create(&magicLink)

	return token
}

// formatSMSMessage creates SMS message based on notification type
func (s *NotificationService) formatSMSMessage(notifType NotificationType, payload NotificationPayload, magicToken string, count int) string {
	loginURL := fmt.Sprintf("%s/login?token=%s", s.frontendURL, magicToken)

	switch notifType {
	case NotifyPingReceived, NotifyRePing:
		fromUser := payload.Data["from_user"].(string)
		if count == 1 {
			return fmt.Sprintf("You have 1 ping from %s. Tap to view: %s", fromUser, loginURL)
		}
		return fmt.Sprintf("You have %d pings waiting. Tap to view: %s", count, loginURL)

	case NotifyPingAccepted:
		acceptor := payload.Data["acceptor"].(string)
		return fmt.Sprintf("%s accepted your Link Up! %s", acceptor, loginURL)

	case NotifyPingRejected:
		rejector := payload.Data["rejector"].(string)
		return fmt.Sprintf("%s declined your Link Up. %s", rejector, loginURL)

	case NotifyLinkUp:
		partner := payload.Data["partner"].(string)
		return fmt.Sprintf("Link Up active with %s! %s", partner, loginURL)

	default:
		return fmt.Sprintf("%s - %s", payload.Title, loginURL)
	}
}

// GetNotificationSettings retrieves user notification preferences
func (s *NotificationService) GetNotificationSettings(userID uint) (*models.NotificationSettings, error) {
	var settings models.NotificationSettings
	err := s.db.Where("user_id = ?", userID).First(&settings).Error

	if err == gorm.ErrRecordNotFound {
		// Create default settings
		settings = models.NotificationSettings{
			UserID:               userID,
			NotifyOnPingReceived: true,
			NotifyOnPingAccepted: true,
			NotifyOnPingRejected: false,
			NotifyOnPingExpired:  false,
			NotifyOnReping:       false,
			NotifyOnStatusChange: false,
		}
		s.db.Create(&settings)
		return &settings, nil
	}

	if err != nil {
		return nil, err
	}

	return &settings, nil
}

// UpdateNotificationSettings updates user notification preferences
func (s *NotificationService) UpdateNotificationSettings(userID uint, updates map[string]bool) (*models.NotificationSettings, error) {
	settings, err := s.GetNotificationSettings(userID)
	if err != nil {
		return nil, err
	}

	// Only update configurable fields
	if val, ok := updates["notify_on_ping_rejected"]; ok {
		settings.NotifyOnPingRejected = val
	}
	if val, ok := updates["notify_on_ping_expired"]; ok {
		settings.NotifyOnPingExpired = val
	}
	if val, ok := updates["notify_on_reping"]; ok {
		settings.NotifyOnReping = val
	}
	if val, ok := updates["notify_on_status_change"]; ok {
		settings.NotifyOnStatusChange = val
	}

	if err := s.db.Save(&settings).Error; err != nil {
		return nil, err
	}

	return settings, nil
}

// SubscribeWebPush adds a web push subscription for a user
func (s *NotificationService) SubscribeWebPush(userID uint, endpoint, p256dh, auth string) error {
	// Check if subscription already exists
	var existing models.WebPushSubscription
	err := s.db.Where("endpoint = ?", endpoint).First(&existing).Error

	if err == nil {
		// Update existing subscription
		existing.UserID = userID
		existing.P256dh = p256dh
		existing.Auth = auth
		existing.Active = true
		return s.db.Save(&existing).Error
	}

	// Create new subscription
	subscription := models.WebPushSubscription{
		UserID:   userID,
		Endpoint: endpoint,
		P256dh:   p256dh,
		Auth:     auth,
		Active:   true,
	}

	return s.db.Create(&subscription).Error
}

// UnsubscribeWebPush removes a web push subscription
func (s *NotificationService) UnsubscribeWebPush(userID uint, endpoint string) error {
	return s.db.Where("user_id = ? AND endpoint = ?", userID, endpoint).
		Delete(&models.WebPushSubscription{}).Error
}

// GetVAPIDPublicKey returns the VAPID public key for client subscription
func (s *NotificationService) GetVAPIDPublicKey() string {
	if s.webPushService == nil {
		return ""
	}
	return s.webPushService.GetVAPIDPublicKey()
}
