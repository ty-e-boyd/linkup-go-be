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
	ErrInvalidStatus        = errors.New("invalid status value")
	ErrCustomStatusNoMessage = errors.New("custom status requires a status message")
	ErrStatusUntilPast      = errors.New("status_until must be in the future")
)

type StatusService struct {
	db    *gorm.DB
	wsHub *websocket.Hub
}

func NewStatusService(db *gorm.DB) *StatusService {
	return &StatusService{
		db: db,
	}
}

// SetWebSocketHub sets the WebSocket hub for broadcasting status updates
func (s *StatusService) SetWebSocketHub(hub *websocket.Hub) {
	s.wsHub = hub
}

// StatusResponse represents the user's current status
type StatusResponse struct {
	Status        models.UserStatus `json:"status"`
	StatusMessage *string           `json:"status_message"`
	StatusUntil   *time.Time        `json:"status_until"`
}

// UpdateStatusRequest represents the status update request
type UpdateStatusRequest struct {
	Status        models.UserStatus `json:"status" binding:"required"`
	StatusMessage *string           `json:"status_message"`
	StatusUntil   *time.Time        `json:"status_until"`
}

// TeamMemberStatus represents a team member's status
type TeamMemberStatus struct {
	UserID        uint              `json:"user_id"`
	Name          string            `json:"name"`
	Email         string            `json:"email"`
	Status        models.UserStatus `json:"status"`
	StatusMessage *string           `json:"status_message"`
	StatusUntil   *time.Time        `json:"status_until"`
}

// GetUserStatus retrieves the current user's status
func (s *StatusService) GetUserStatus(userID uint) (*StatusResponse, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	return &StatusResponse{
		Status:        user.CurrentStatus,
		StatusMessage: user.StatusMessage,
		StatusUntil:   user.StatusUntil,
	}, nil
}

// UpdateUserStatus updates the user's status
func (s *StatusService) UpdateUserStatus(userID uint, req UpdateStatusRequest) (*StatusResponse, error) {
	// Validate status
	if !isValidStatus(req.Status) {
		return nil, ErrInvalidStatus
	}

	// Custom status requires message
	if req.Status == models.StatusCustom && (req.StatusMessage == nil || *req.StatusMessage == "") {
		return nil, ErrCustomStatusNoMessage
	}

	// status_until must be in future if provided
	if req.StatusUntil != nil && req.StatusUntil.Before(time.Now()) {
		return nil, ErrStatusUntilPast
	}

	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, ErrUserNotFound
	}

	// Update status fields
	user.CurrentStatus = req.Status
	user.StatusMessage = req.StatusMessage
	user.StatusUntil = req.StatusUntil

	if err := s.db.Save(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to update status: %w", err)
	}

	// Broadcast status update to team members
	s.broadcastStatusUpdate(userID, user.CurrentStatus, user.StatusMessage)

	return &StatusResponse{
		Status:        user.CurrentStatus,
		StatusMessage: user.StatusMessage,
		StatusUntil:   user.StatusUntil,
	}, nil
}

// GetTeamMemberStatuses returns statuses for all members of a team
func (s *StatusService) GetTeamMemberStatuses(teamID uint) ([]TeamMemberStatus, error) {
	var teamMembers []models.TeamMember
	if err := s.db.Where("team_id = ?", teamID).
		Preload("User").
		Find(&teamMembers).Error; err != nil {
		return nil, err
	}

	statuses := make([]TeamMemberStatus, 0, len(teamMembers))
	for _, tm := range teamMembers {
		statuses = append(statuses, TeamMemberStatus{
			UserID:        tm.User.ID,
			Name:          tm.User.Name,
			Email:         tm.User.Email,
			Status:        tm.User.CurrentStatus,
			StatusMessage: tm.User.StatusMessage,
			StatusUntil:   tm.User.StatusUntil,
		})
	}

	return statuses, nil
}

// ResetUserStatus resets a user's status to available
func (s *StatusService) ResetUserStatus(userID uint) error {
	return s.db.Model(&models.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"current_status": models.StatusAvailable,
			"status_message": nil,
			"status_until":   nil,
		}).Error
}

// ResetExpiredStatuses resets statuses for users past their status_until time
func (s *StatusService) ResetExpiredStatuses() (int, error) {
	now := time.Now()

	result := s.db.Model(&models.User{}).
		Where("status_until IS NOT NULL AND status_until <= ?", now).
		Updates(map[string]interface{}{
			"current_status": models.StatusAvailable,
			"status_message": nil,
			"status_until":   nil,
		})

	if result.Error != nil {
		return 0, result.Error
	}

	return int(result.RowsAffected), nil
}

// ResetMidnightStatuses resets statuses for users past midnight
// This is a simplified version that uses UTC. In production, you'd want to:
// 1. Store user timezone preference
// 2. Calculate midnight in their timezone
// 3. Reset accordingly
func (s *StatusService) ResetMidnightStatuses() (int, error) {
	// Get all users who haven't been reset today
	now := time.Now().UTC()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	// For simplicity, reset all users at UTC midnight
	// In production, this would check each user's timezone
	var users []models.User
	if err := s.db.Where("updated_at < ?", midnight).Find(&users).Error; err != nil {
		return 0, err
	}

	resetCount := 0
	for _, user := range users {
		// Skip if already available
		if user.CurrentStatus == models.StatusAvailable {
			continue
		}

		if err := s.ResetUserStatus(user.ID); err != nil {
			continue // Log error but continue with others
		}
		resetCount++
	}

	return resetCount, nil
}

// CanReceivePing checks if a user can receive pings based on their status
func (s *StatusService) CanReceivePing(userID uint) (bool, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return false, ErrUserNotFound
	}

	// DND and Remote block all pings
	if user.CurrentStatus == models.StatusDND || user.CurrentStatus == models.StatusRemote {
		return false, nil
	}

	return true, nil
}

// GetUserTeamIDs returns all team IDs the user is a member of
func (s *StatusService) GetUserTeamIDs(userID uint) ([]uint, error) {
	var teamMembers []models.TeamMember
	if err := s.db.Where("user_id = ?", userID).Find(&teamMembers).Error; err != nil {
		return nil, err
	}

	teamIDs := make([]uint, 0, len(teamMembers))
	for _, tm := range teamMembers {
		teamIDs = append(teamIDs, tm.TeamID)
	}

	return teamIDs, nil
}

// isValidStatus checks if the status is one of the valid enum values
func isValidStatus(status models.UserStatus) bool {
	switch status {
	case models.StatusAvailable, models.StatusDeepWork, models.StatusDND, models.StatusRemote, models.StatusCustom:
		return true
	default:
		return false
	}
}

// broadcastStatusUpdate broadcasts status changes to team members via WebSocket
func (s *StatusService) broadcastStatusUpdate(userID uint, status models.UserStatus, statusMessage *string) {
	if s.wsHub == nil {
		return
	}

	// Get user's teams
	teamIDs, err := s.GetUserTeamIDs(userID)
	if err != nil {
		return
	}

	// Create status update message
	message := websocket.StatusUpdatedMessage{
		Type:          "status_updated",
		UserID:        userID,
		Status:        string(status),
		StatusMessage: statusMessage,
	}

	// Broadcast to all team members
	s.wsHub.BroadcastToTeams(teamIDs, message)
}
