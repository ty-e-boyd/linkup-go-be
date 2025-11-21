package services

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"linkup/internal/models"
	"linkup/internal/websocket"
)

var (
	ErrNotTeamMembers    = errors.New("users are not on the same team")
	ErrCooldownActive    = errors.New("cooldown active - cannot ping yet")
	ErrUserUnavailable   = errors.New("user is unavailable")
	ErrPingNotFound      = errors.New("ping not found")
	ErrNotPingRecipient  = errors.New("you are not the recipient of this ping")
	ErrAlreadyResponded  = errors.New("ping already responded to")
)

type PingService struct {
	db              *gorm.DB
	statusService   *StatusService
	calendarService *CalendarService
	wsHub           *websocket.Hub
	smsService      *SMSService
}

func NewPingService(db *gorm.DB, statusSvc *StatusService, calendarSvc *CalendarService, hub *websocket.Hub, smsSvc *SMSService) *PingService {
	return &PingService{
		db:              db,
		statusService:   statusSvc,
		calendarService: calendarSvc,
		wsHub:           hub,
		smsService:      smsSvc,
	}
}

// CreatePingRequest represents the ping creation request
type CreatePingRequest struct {
	ToUserIDs []uint `json:"to_user_ids" binding:"required,min=1"`
	TeamID    uint   `json:"team_id" binding:"required"`
}

// PingResult represents the result of creating a ping to one user
type PingResult struct {
	UserID  uint   `json:"user_id"`
	Success bool   `json:"success"`
	PingID  *uint  `json:"ping_id,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// CreatePings creates pings to multiple users
func (s *PingService) CreatePings(fromUserID uint, req CreatePingRequest) ([]PingResult, error) {
	results := make([]PingResult, 0, len(req.ToUserIDs))

	for _, toUserID := range req.ToUserIDs {
		result := s.createSinglePing(fromUserID, toUserID, req.TeamID)
		results = append(results, result)
	}

	return results, nil
}

// createSinglePing creates a ping to one user with all validations
func (s *PingService) createSinglePing(fromUserID, toUserID, teamID uint) PingResult {
	// Check if users are on the same team
	if !s.areTeamMembers(fromUserID, toUserID, teamID) {
		return PingResult{
			UserID:  toUserID,
			Success: false,
			Reason:  "Not on the same team",
		}
	}

	// Check cooldown
	if s.isCooldownActive(fromUserID, toUserID) {
		return PingResult{
			UserID:  toUserID,
			Success: false,
			Reason:  "Please wait before pinging again (15 min cooldown)",
		}
	}

	// Get recipient's name for messages
	var toUser models.User
	s.db.First(&toUser, toUserID)

	// Check recipient status
	canReceive, err := s.statusService.CanReceivePing(toUserID)
	if err == nil && !canReceive {
		var statusMsg string
		s.db.Model(&models.User{}).Where("id = ?", toUserID).
			Select("current_status").Scan(&statusMsg)
		return PingResult{
			UserID:  toUserID,
			Success: false,
			Reason:  fmt.Sprintf("%s has status: %s", toUser.Name, statusMsg),
		}
	}

	// Check Google Calendar availability
	if s.calendarService != nil {
		availability, err := s.calendarService.CheckUserAvailability(toUserID)
		if err == nil && !availability.Available {
			return PingResult{
				UserID:  toUserID,
				Success: false,
				Reason:  availability.Message,
			}
		}
	}

	// Create ping record
	ping := models.Ping{
		FromUserID: fromUserID,
		ToUserID:   toUserID,
		TeamID:     teamID,
		Status:     models.PingPending,
		ExpiresAt:  time.Now().Add(60 * time.Minute),
	}

	if err := s.db.Create(&ping).Error; err != nil {
		return PingResult{
			UserID:  toUserID,
			Success: false,
			Reason:  "Failed to create ping",
		}
	}

	// Send notifications
	s.notifyPingReceived(ping.ID, fromUserID, toUserID)

	return PingResult{
		UserID:  toUserID,
		Success: true,
		PingID:  &ping.ID,
	}
}

// ConfirmPing confirms a ping and sets up Link Up status
func (s *PingService) ConfirmPing(pingID, userID uint) error {
	var ping models.Ping
	if err := s.db.Preload("FromUser").Preload("ToUser").First(&ping, pingID).Error; err != nil {
		return ErrPingNotFound
	}

	// Only recipient can confirm
	if ping.ToUserID != userID {
		return ErrNotPingRecipient
	}

	// Check if already responded
	if ping.Status != models.PingPending {
		return ErrAlreadyResponded
	}

	tx := s.db.Begin()

	// Update ping status
	ping.Status = models.PingConfirmed
	if err := tx.Save(&ping).Error; err != nil {
		tx.Rollback()
		return err
	}

	// Set both users to unavailable (in collaboration)
	tx.Model(&models.User{}).Where("id IN ?", []uint{ping.FromUserID, ping.ToUserID}).
		Update("current_status", "unavailable")

	// Cancel all other pending pings FROM the sender
	var otherPings []models.Ping
	tx.Where("from_user_id = ? AND id != ? AND status = ?", ping.FromUserID, pingID, models.PingPending).
		Find(&otherPings)

	for _, otherPing := range otherPings {
		otherPing.Status = models.PingExpired
		otherPing.ResponseMessage = ptrString(fmt.Sprintf("%s is collaborating with someone else", ping.FromUser.Name))
		tx.Save(&otherPing)

		// Notify cancelled recipients
		s.notifyPingCancelled(otherPing.ID, otherPing.ToUserID, *otherPing.ResponseMessage)
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Broadcast Link Up status
	s.broadcastLinkUpStatus(ping.FromUserID, ping.ToUserID, true)

	// Notify sender of acceptance
	s.notifyPingConfirmed(pingID, ping.FromUserID, ping.ToUser.Name)

	return nil
}

// RejectPing rejects a ping and creates cooldown
func (s *PingService) RejectPing(pingID, userID uint, responseMessage *string) error {
	var ping models.Ping
	if err := s.db.Preload("FromUser").Preload("ToUser").First(&ping, pingID).Error; err != nil {
		return ErrPingNotFound
	}

	// Only recipient can reject
	if ping.ToUserID != userID {
		return ErrNotPingRecipient
	}

	// Check if already responded
	if ping.Status != models.PingPending {
		return ErrAlreadyResponded
	}

	tx := s.db.Begin()

	// Update ping status
	ping.Status = models.PingRejected
	ping.ResponseMessage = responseMessage
	if err := tx.Save(&ping).Error; err != nil {
		tx.Rollback()
		return err
	}

	// Create 15-minute cooldown
	cooldown := models.PingCooldown{
		FromUserID:    ping.FromUserID,
		ToUserID:      ping.ToUserID,
		CooldownUntil: time.Now().Add(15 * time.Minute),
	}
	if err := tx.Create(&cooldown).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Notify sender of rejection
	reason := "Declined"
	if responseMessage != nil {
		reason = *responseMessage
	}
	s.notifyPingRejected(pingID, ping.FromUserID, ping.ToUser.Name, reason)

	return nil
}

// ClearLinkUp clears Link Up status for both users
func (s *PingService) ClearLinkUp(pingID, userID uint) error {
	var ping models.Ping
	if err := s.db.First(&ping, pingID).Error; err != nil {
		return ErrPingNotFound
	}

	// Only users involved in the ping can clear
	if ping.FromUserID != userID && ping.ToUserID != userID {
		return errors.New("not authorized to clear this Link Up")
	}

	// Set both users back to available
	s.db.Model(&models.User{}).Where("id IN ?", []uint{ping.FromUserID, ping.ToUserID}).
		Update("current_status", models.StatusAvailable)

	// Broadcast status change
	s.broadcastLinkUpStatus(ping.FromUserID, ping.ToUserID, false)

	return nil
}

// GetActivePings returns all active pings for a user
func (s *PingService) GetActivePings(userID uint) ([]models.Ping, error) {
	var pings []models.Ping
	err := s.db.Where("(from_user_id = ? OR to_user_id = ?) AND status = ?", userID, userID, models.PingPending).
		Preload("FromUser").
		Preload("ToUser").
		Preload("Team").
		Order("created_at DESC").
		Find(&pings).Error

	return pings, err
}

// GetPingHistory returns paginated ping history
func (s *PingService) GetPingHistory(userID uint, status string, pingType string, page, limit int) ([]models.Ping, int64, error) {
	query := s.db.Model(&models.Ping{})

	// Filter by type (sent/received)
	if pingType == "sent" {
		query = query.Where("from_user_id = ?", userID)
	} else if pingType == "received" {
		query = query.Where("to_user_id = ?", userID)
	} else {
		query = query.Where("from_user_id = ? OR to_user_id = ?", userID, userID)
	}

	// Filter by status
	if status != "" {
		query = query.Where("status = ?", status)
	}

	// Get total count
	var total int64
	query.Count(&total)

	// Get paginated results
	var pings []models.Ping
	offset := (page - 1) * limit
	err := query.
		Preload("FromUser").
		Preload("ToUser").
		Preload("Team").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&pings).Error

	return pings, total, err
}

// ProcessRePings finds pending pings that need re-ping notification
func (s *PingService) ProcessRePings() (int, error) {
	thirtyMinutesAgo := time.Now().Add(-30 * time.Minute)

	var pings []models.Ping
	err := s.db.Where("status = ? AND reminded_at IS NULL AND created_at < ?", models.PingPending, thirtyMinutesAgo).
		Preload("FromUser").
		Preload("ToUser").
		Find(&pings).Error

	if err != nil {
		return 0, err
	}

	count := 0
	for _, ping := range pings {
		// Update reminded_at
		now := time.Now()
		s.db.Model(&ping).Update("reminded_at", now)

		// Send re-ping notification
		s.notifyRePing(ping.ID, ping.FromUserID, ping.ToUserID)
		count++
	}

	return count, nil
}

// ProcessExpirations expires old pending pings
func (s *PingService) ProcessExpirations() (int, error) {
	result := s.db.Model(&models.Ping{}).
		Where("status = ? AND expires_at < ?", models.PingPending, time.Now()).
		Update("status", models.PingExpired)

	return int(result.RowsAffected), result.Error
}

// ClearExpiredLinkUps resets users who have been in Link Up for >15 minutes
func (s *PingService) ClearExpiredLinkUps() (int, error) {
	fifteenMinutesAgo := time.Now().Add(-15 * time.Minute)

	// Find confirmed pings older than 15 minutes
	var pings []models.Ping
	err := s.db.Where("status = ? AND updated_at < ?", models.PingConfirmed, fifteenMinutesAgo).
		Find(&pings).Error

	if err != nil {
		return 0, err
	}

	count := 0
	for _, ping := range pings {
		// Reset both users to available
		s.db.Model(&models.User{}).Where("id IN ?", []uint{ping.FromUserID, ping.ToUserID}).
			Update("current_status", models.StatusAvailable)

		// Broadcast status change
		s.broadcastLinkUpStatus(ping.FromUserID, ping.ToUserID, false)
		count++
	}

	return count, nil
}

// Helper functions

func (s *PingService) areTeamMembers(user1ID, user2ID, teamID uint) bool {
	var count int64
	s.db.Model(&models.TeamMember{}).
		Where("team_id = ? AND user_id IN ?", teamID, []uint{user1ID, user2ID}).
		Count(&count)
	return count == 2
}

func (s *PingService) isCooldownActive(fromUserID, toUserID uint) bool {
	var cooldown models.PingCooldown
	err := s.db.Where("from_user_id = ? AND to_user_id = ? AND cooldown_until > ?",
		fromUserID, toUserID, time.Now()).
		First(&cooldown).Error
	return err == nil
}

func (s *PingService) notifyPingReceived(pingID, fromUserID, toUserID uint) {
	var fromUser models.User
	var ping models.Ping
	s.db.First(&fromUser, fromUserID)
	s.db.First(&ping, pingID)

	message := websocket.PingReceivedMessage{
		Type:   "ping_received",
		PingID: pingID,
		FromUser: websocket.UserInfo{
			ID:     fromUser.ID,
			Name:   fromUser.Name,
			Status: string(fromUser.CurrentStatus),
		},
		TeamID:    ping.TeamID,
		CreatedAt: ping.CreatedAt,
	}

	// Send via WebSocket if online, otherwise SMS
	if s.wsHub != nil && s.wsHub.IsUserOnline(toUserID) {
		s.wsHub.SendToUser(toUserID, message)
	} else if s.smsService != nil {
		// Fallback to SMS
		var toUser models.User
		s.db.First(&toUser, toUserID)
		if toUser.PhoneVerified {
			smsMsg := fmt.Sprintf("%s wants to Link Up! Reply to respond.", fromUser.Name)
			s.smsService.SendSMS(toUser.Phone, smsMsg)
		}
	}
}

func (s *PingService) notifyPingConfirmed(pingID, toUserID uint, acceptorName string) {
	var acceptor models.User
	s.db.Where("name = ?", acceptorName).First(&acceptor)

	message := websocket.PingConfirmedMessage{
		Type:   "ping_confirmed",
		PingID: pingID,
		ByUser: websocket.UserInfo{
			ID:     acceptor.ID,
			Name:   acceptor.Name,
			Status: string(acceptor.CurrentStatus),
		},
	}

	// Send via WebSocket if online, otherwise SMS
	if s.wsHub != nil && s.wsHub.IsUserOnline(toUserID) {
		s.wsHub.SendToUser(toUserID, message)
	} else if s.smsService != nil {
		var toUser models.User
		s.db.First(&toUser, toUserID)
		if toUser.PhoneVerified {
			smsMsg := fmt.Sprintf("%s accepted your Link Up request!", acceptorName)
			s.smsService.SendSMS(toUser.Phone, smsMsg)
		}
	}

	// Also notify with Link Up message
	linkUpMsg := websocket.LinkUpMessage{
		Type: "link_up",
		WithUser: websocket.UserInfo{
			ID:     acceptor.ID,
			Name:   acceptor.Name,
			Status: string(acceptor.CurrentStatus),
		},
		ClearInMinutes: 15,
	}
	if s.wsHub != nil {
		s.wsHub.SendToUser(toUserID, linkUpMsg)
	}
}

func (s *PingService) notifyPingRejected(pingID, toUserID uint, rejectorName, reason string) {
	var rejector models.User
	s.db.Where("name = ?", rejectorName).First(&rejector)

	responseMsg := reason
	message := websocket.PingRejectedMessage{
		Type:   "ping_rejected",
		PingID: pingID,
		ByUser: websocket.UserInfo{
			ID:     rejector.ID,
			Name:   rejector.Name,
			Status: string(rejector.CurrentStatus),
		},
		ResponseMessage: &responseMsg,
	}

	// Send via WebSocket if online, otherwise SMS
	if s.wsHub != nil && s.wsHub.IsUserOnline(toUserID) {
		s.wsHub.SendToUser(toUserID, message)
	} else if s.smsService != nil {
		var toUser models.User
		s.db.First(&toUser, toUserID)
		if toUser.PhoneVerified {
			smsMsg := fmt.Sprintf("%s declined your Link Up: %s", rejectorName, reason)
			s.smsService.SendSMS(toUser.Phone, smsMsg)
		}
	}
}

func (s *PingService) notifyPingCancelled(pingID, toUserID uint, reason string) {
	message := websocket.PingCancelledMessage{
		Type:   "ping_cancelled",
		PingID: pingID,
		Reason: reason,
	}

	// Send via WebSocket if online, otherwise SMS
	if s.wsHub != nil && s.wsHub.IsUserOnline(toUserID) {
		s.wsHub.SendToUser(toUserID, message)
	} else if s.smsService != nil {
		var toUser models.User
		s.db.First(&toUser, toUserID)
		if toUser.PhoneVerified {
			s.smsService.SendSMS(toUser.Phone, fmt.Sprintf("Ping cancelled: %s", reason))
		}
	}
}

func (s *PingService) notifyRePing(pingID, fromUserID, toUserID uint) {
	var fromUser models.User
	var ping models.Ping
	s.db.First(&fromUser, fromUserID)
	s.db.First(&ping, pingID)

	message := websocket.PingReceivedMessage{
		Type:   "ping_received",
		PingID: pingID,
		FromUser: websocket.UserInfo{
			ID:     fromUser.ID,
			Name:   fromUser.Name,
			Status: string(fromUser.CurrentStatus),
		},
		TeamID:    ping.TeamID,
		CreatedAt: ping.CreatedAt,
	}

	// Send via WebSocket if online, otherwise SMS
	if s.wsHub != nil && s.wsHub.IsUserOnline(toUserID) {
		s.wsHub.SendToUser(toUserID, message)
	} else if s.smsService != nil {
		var toUser models.User
		s.db.First(&toUser, toUserID)
		if toUser.PhoneVerified {
			smsMsg := fmt.Sprintf("Reminder: %s wants to Link Up!", fromUser.Name)
			s.smsService.SendSMS(toUser.Phone, smsMsg)
		}
	}
}

func (s *PingService) broadcastLinkUpStatus(user1ID, user2ID uint, active bool) {
	if s.wsHub == nil {
		return
	}

	var user1, user2 models.User
	s.db.First(&user1, user1ID)
	s.db.First(&user2, user2ID)

	if active {
		// Notify each user they are in Link Up with the other
		linkUpMsg1 := websocket.LinkUpMessage{
			Type: "link_up",
			WithUser: websocket.UserInfo{
				ID:     user2.ID,
				Name:   user2.Name,
				Status: string(user2.CurrentStatus),
			},
			ClearInMinutes: 15,
		}
		s.wsHub.SendToUser(user1ID, linkUpMsg1)

		linkUpMsg2 := websocket.LinkUpMessage{
			Type: "link_up",
			WithUser: websocket.UserInfo{
				ID:     user1.ID,
				Name:   user1.Name,
				Status: string(user1.CurrentStatus),
			},
			ClearInMinutes: 15,
		}
		s.wsHub.SendToUser(user2ID, linkUpMsg2)
	} else {
		// Notify Link Up cleared
		clearMsg1 := websocket.LinkUpClearedMessage{
			Type: "link_up_cleared",
			WithUser: websocket.UserInfo{
				ID:     user2.ID,
				Name:   user2.Name,
				Status: string(user2.CurrentStatus),
			},
		}
		s.wsHub.SendToUser(user1ID, clearMsg1)

		clearMsg2 := websocket.LinkUpClearedMessage{
			Type: "link_up_cleared",
			WithUser: websocket.UserInfo{
				ID:     user1.ID,
				Name:   user1.Name,
				Status: string(user1.CurrentStatus),
			},
		}
		s.wsHub.SendToUser(user2ID, clearMsg2)
	}

	// Broadcast status change to team members
	var teamIDs []uint
	s.db.Model(&models.TeamMember{}).
		Where("user_id IN ?", []uint{user1ID, user2ID}).
		Distinct("team_id").
		Pluck("team_id", &teamIDs)

	for _, userID := range []uint{user1ID, user2ID} {
		var user models.User
		s.db.First(&user, userID)

		statusMsg := websocket.StatusUpdatedMessage{
			Type:          "status_updated",
			UserID:        user.ID,
			Status:        string(user.CurrentStatus),
			StatusMessage: user.StatusMessage,
		}
		s.wsHub.BroadcastToTeams(teamIDs, statusMsg)
	}
}

func ptrString(s string) *string {
	return &s
}
