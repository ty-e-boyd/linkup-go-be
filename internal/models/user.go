package models

import (
	"time"

	"gorm.io/gorm"
)

// UserStatus represents the possible status values for a user
type UserStatus string

const (
	StatusAvailable UserStatus = "available"
	StatusDeepWork  UserStatus = "deep_work"
	StatusDND       UserStatus = "dnd"
	StatusRemote    UserStatus = "remote"
	StatusCustom    UserStatus = "custom"
)

// User represents a user in the system
type User struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Name      string         `gorm:"not null" json:"name"`
	Email     string         `gorm:"uniqueIndex;not null" json:"email"`
	Phone     string         `gorm:"not null" json:"phone"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// Google Calendar Integration
	GoogleCalendarToken   *string `json:"-"` // OAuth access token
	GoogleCalendarRefresh *string `json:"-"` // OAuth refresh token

	// Status Management
	CurrentStatus UserStatus `gorm:"type:varchar(20);default:'available'" json:"current_status"`
	StatusMessage *string    `json:"status_message"`
	StatusUntil   *time.Time `json:"status_until"`

	// Push Notifications
	WebPushSubscription *string `gorm:"type:jsonb" json:"-"` // JSONB field for push subscription data

	// Verification Flags
	EmailVerified bool `gorm:"default:false" json:"email_verified"`
	PhoneVerified bool `gorm:"default:false" json:"phone_verified"`

	// Session Management (for single session enforcement)
	LastSessionID *string `json:"-"`

	// Relationships
	TeamsOwned      []Team           `gorm:"foreignKey:AdminID" json:"teams_owned,omitempty"`
	TeamMemberships []TeamMember     `gorm:"foreignKey:UserID" json:"team_memberships,omitempty"`
	PingsSent       []Ping           `gorm:"foreignKey:FromUserID" json:"pings_sent,omitempty"`
	PingsReceived   []Ping           `gorm:"foreignKey:ToUserID" json:"pings_received,omitempty"`
	MagicLinks      []MagicLink      `gorm:"foreignKey:UserID" json:"-"`
	Verifications   []PhoneVerification `gorm:"foreignKey:UserID" json:"-"`
}

// BeforeCreate hook to validate status
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.CurrentStatus == "" {
		u.CurrentStatus = StatusAvailable
	}
	return nil
}
