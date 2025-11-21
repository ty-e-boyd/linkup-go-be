package services

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"linkup/internal/models"
)

var (
	ErrTeamNotFound         = errors.New("team not found")
	ErrNotTeamMember        = errors.New("you are not a member of this team")
	ErrNotTeamAdmin         = errors.New("only team admin can perform this action")
	ErrCannotRemoveSelf     = errors.New("admin cannot remove themselves from team")
	ErrInvalidInvite        = errors.New("invalid or expired invitation")
	ErrNewAdminNotMember    = errors.New("new admin must be a team member")
)

type TeamService struct {
	db           *gorm.DB
	emailService *EmailService
}

func NewTeamService(db *gorm.DB, emailSvc *EmailService) *TeamService {
	return &TeamService{
		db:           db,
		emailService: emailSvc,
	}
}

// CreateTeamRequest represents the team creation request
type CreateTeamRequest struct {
	Name    string  `json:"name" binding:"required"`
	IconURL *string `json:"icon_url"`
}

// UpdateTeamRequest represents the team update request
type UpdateTeamRequest struct {
	Name    string  `json:"name" binding:"required"`
	IconURL *string `json:"icon_url"`
}

// TeamWithMembers represents team with member details
type TeamWithMembers struct {
	ID          uint                `json:"id"`
	Name        string              `json:"name"`
	IconURL     *string             `json:"icon_url"`
	AdminID     uint                `json:"admin_id"`
	MemberCount int64               `json:"member_count"`
	Members     []TeamMemberDetails `json:"members,omitempty"`
}

// TeamMemberDetails represents member with their status
type TeamMemberDetails struct {
	UserID        uint               `json:"user_id"`
	Name          string             `json:"name"`
	Email         string             `json:"email"`
	CurrentStatus models.UserStatus  `json:"current_status"`
	StatusMessage *string            `json:"status_message"`
}

// CreateTeam creates a new team with the user as admin
func (s *TeamService) CreateTeam(userID uint, req CreateTeamRequest) (*models.Team, error) {
	team := models.Team{
		Name:    req.Name,
		AdminID: userID,
		IconURL: req.IconURL,
	}

	tx := s.db.Begin()

	// Create team
	if err := tx.Create(&team).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to create team: %w", err)
	}

	// Add creator as team member
	teamMember := models.TeamMember{
		TeamID: team.ID,
		UserID: userID,
	}
	if err := tx.Create(&teamMember).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to add user to team: %w", err)
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &team, nil
}

// GetUserTeams returns all teams the user is a member of
func (s *TeamService) GetUserTeams(userID uint) ([]TeamWithMembers, error) {
	var teamMembers []models.TeamMember
	if err := s.db.Where("user_id = ?", userID).
		Preload("Team").
		Find(&teamMembers).Error; err != nil {
		return nil, err
	}

	teams := make([]TeamWithMembers, 0, len(teamMembers))
	for _, tm := range teamMembers {
		// Count members for each team
		var memberCount int64
		s.db.Model(&models.TeamMember{}).Where("team_id = ?", tm.TeamID).Count(&memberCount)

		teams = append(teams, TeamWithMembers{
			ID:          tm.Team.ID,
			Name:        tm.Team.Name,
			IconURL:     tm.Team.IconURL,
			AdminID:     tm.Team.AdminID,
			MemberCount: memberCount,
		})
	}

	return teams, nil
}

// GetTeamDetails returns team with all member details
func (s *TeamService) GetTeamDetails(teamID uint, requestingUserID uint) (*TeamWithMembers, error) {
	// Check if user is team member
	if !s.IsTeamMember(teamID, requestingUserID) {
		return nil, ErrNotTeamMember
	}

	var team models.Team
	if err := s.db.First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTeamNotFound
		}
		return nil, err
	}

	// Get all team members with user details
	var teamMembers []models.TeamMember
	if err := s.db.Where("team_id = ?", teamID).
		Preload("User").
		Find(&teamMembers).Error; err != nil {
		return nil, err
	}

	members := make([]TeamMemberDetails, 0, len(teamMembers))
	for _, tm := range teamMembers {
		members = append(members, TeamMemberDetails{
			UserID:        tm.User.ID,
			Name:          tm.User.Name,
			Email:         tm.User.Email,
			CurrentStatus: tm.User.CurrentStatus,
			StatusMessage: tm.User.StatusMessage,
		})
	}

	return &TeamWithMembers{
		ID:          team.ID,
		Name:        team.Name,
		IconURL:     team.IconURL,
		AdminID:     team.AdminID,
		MemberCount: int64(len(members)),
		Members:     members,
	}, nil
}

// UpdateTeam updates team details (admin only)
func (s *TeamService) UpdateTeam(teamID uint, userID uint, req UpdateTeamRequest) (*models.Team, error) {
	// Check if user is admin
	if !s.IsTeamAdmin(teamID, userID) {
		return nil, ErrNotTeamAdmin
	}

	var team models.Team
	if err := s.db.First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTeamNotFound
		}
		return nil, err
	}

	// Update fields
	team.Name = req.Name
	team.IconURL = req.IconURL

	if err := s.db.Save(&team).Error; err != nil {
		return nil, fmt.Errorf("failed to update team: %w", err)
	}

	return &team, nil
}

// InviteMember creates an invite and sends email (admin only)
func (s *TeamService) InviteMember(teamID uint, adminID uint, email string) (*models.TeamInvite, error) {
	// Check if user is admin
	if !s.IsTeamAdmin(teamID, adminID) {
		return nil, ErrNotTeamAdmin
	}

	// Get team details for email
	var team models.Team
	if err := s.db.First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTeamNotFound
		}
		return nil, err
	}

	// Check if user is already a member
	var existingMember models.TeamMember
	err := s.db.Joins("JOIN users ON users.id = team_members.user_id").
		Where("team_members.team_id = ? AND users.email = ?", teamID, email).
		First(&existingMember).Error

	if err == nil {
		return nil, errors.New("user is already a team member")
	}

	// Create invite
	invite := models.TeamInvite{
		TeamID: teamID,
		Email:  email,
		Token:  uuid.New().String(),
	}

	if err := s.db.Create(&invite).Error; err != nil {
		return nil, fmt.Errorf("failed to create invite: %w", err)
	}

	// Send invite email
	s.emailService.SendTeamInvite(email, team.Name, invite.Token)

	return &invite, nil
}

// JoinTeamWithToken processes team invitation
func (s *TeamService) JoinTeamWithToken(token string, userID *uint) (*models.Team, bool, error) {
	var invite models.TeamInvite
	if err := s.db.Where("token = ? AND used = ?", token, false).
		Preload("Team").
		First(&invite).Error; err != nil {
		return nil, false, ErrInvalidInvite
	}

	// Check if invite expired
	if invite.IsExpired() {
		return nil, false, ErrInvalidInvite
	}

	// If user is not logged in, return team info and requiresAuth flag
	if userID == nil {
		return &invite.Team, true, nil
	}

	// User is logged in, add to team
	tx := s.db.Begin()

	// Check if already a member
	var existingMember models.TeamMember
	err := tx.Where("team_id = ? AND user_id = ?", invite.TeamID, *userID).
		First(&existingMember).Error

	if err == nil {
		// Already a member, just mark invite as used
		invite.Used = true
		tx.Save(&invite)
		tx.Commit()
		return &invite.Team, false, nil
	}

	// Add as team member
	teamMember := models.TeamMember{
		TeamID: invite.TeamID,
		UserID: *userID,
	}
	if err := tx.Create(&teamMember).Error; err != nil {
		tx.Rollback()
		return nil, false, fmt.Errorf("failed to add user to team: %w", err)
	}

	// Mark invite as used
	invite.Used = true
	if err := tx.Save(&invite).Error; err != nil {
		tx.Rollback()
		return nil, false, fmt.Errorf("failed to mark invite as used: %w", err)
	}

	if err := tx.Commit().Error; err != nil {
		return nil, false, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &invite.Team, false, nil
}

// AddUserToTeamByEmail adds user to team after signup via invite
func (s *TeamService) AddUserToTeamByEmail(teamID uint, email string) error {
	// Find user by email
	var user models.User
	if err := s.db.Where("email = ?", email).First(&user).Error; err != nil {
		return ErrUserNotFound
	}

	// Check if already a member
	var existingMember models.TeamMember
	err := s.db.Where("team_id = ? AND user_id = ?", teamID, user.ID).
		First(&existingMember).Error

	if err == nil {
		// Already a member
		return nil
	}

	// Add as team member
	teamMember := models.TeamMember{
		TeamID: teamID,
		UserID: user.ID,
	}
	if err := s.db.Create(&teamMember).Error; err != nil {
		return fmt.Errorf("failed to add user to team: %w", err)
	}

	return nil
}

// RemoveMember removes a user from team (admin only)
func (s *TeamService) RemoveMember(teamID uint, adminID uint, userIDToRemove uint) error {
	// Check if user is admin
	if !s.IsTeamAdmin(teamID, adminID) {
		return ErrNotTeamAdmin
	}

	// Cannot remove yourself if you're the admin
	if adminID == userIDToRemove {
		return ErrCannotRemoveSelf
	}

	// Remove team member
	result := s.db.Where("team_id = ? AND user_id = ?", teamID, userIDToRemove).
		Delete(&models.TeamMember{})

	if result.Error != nil {
		return fmt.Errorf("failed to remove member: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrNotTeamMember
	}

	// Cancel active pings involving this user in this team
	s.db.Model(&models.Ping{}).
		Where("team_id = ? AND (from_user_id = ? OR to_user_id = ?) AND status = ?",
			teamID, userIDToRemove, userIDToRemove, models.PingPending).
		Update("status", models.PingExpired)

	return nil
}

// TransferAdmin transfers admin rights to another team member
func (s *TeamService) TransferAdmin(teamID uint, currentAdminID uint, newAdminID uint) (*models.Team, error) {
	// Check if user is current admin
	if !s.IsTeamAdmin(teamID, currentAdminID) {
		return nil, ErrNotTeamAdmin
	}

	// Check if new admin is a team member
	if !s.IsTeamMember(teamID, newAdminID) {
		return nil, ErrNewAdminNotMember
	}

	var team models.Team
	if err := s.db.First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTeamNotFound
		}
		return nil, err
	}

	// Transfer admin
	team.AdminID = newAdminID
	if err := s.db.Save(&team).Error; err != nil {
		return nil, fmt.Errorf("failed to transfer admin: %w", err)
	}

	return &team, nil
}

// IsTeamMember checks if user is a member of the team
func (s *TeamService) IsTeamMember(teamID uint, userID uint) bool {
	var count int64
	s.db.Model(&models.TeamMember{}).
		Where("team_id = ? AND user_id = ?", teamID, userID).
		Count(&count)
	return count > 0
}

// IsTeamAdmin checks if user is the admin of the team
func (s *TeamService) IsTeamAdmin(teamID uint, userID uint) bool {
	var team models.Team
	if err := s.db.First(&team, teamID).Error; err != nil {
		return false
	}
	return team.AdminID == userID
}

// GetInviteByToken retrieves an invite by token
func (s *TeamService) GetInviteByToken(token string) (*models.TeamInvite, error) {
	var invite models.TeamInvite
	if err := s.db.Where("token = ?", token).
		Preload("Team").
		First(&invite).Error; err != nil {
		return nil, ErrInvalidInvite
	}
	return &invite, nil
}
