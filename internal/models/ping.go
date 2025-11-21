package models

import (
	"time"

	"gorm.io/gorm"
)

// PingStatus represents the possible status values for a ping
type PingStatus string

const (
	PingPending   PingStatus = "pending"
	PingConfirmed PingStatus = "confirmed"
	PingRejected  PingStatus = "rejected"
	PingExpired   PingStatus = "expired"
)

// Ping represents a ping sent from one user to another within a team
type Ping struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	FromUserID uint           `gorm:"not null;index" json:"from_user_id"`
	ToUserID   uint           `gorm:"not null;index" json:"to_user_id"`
	TeamID     uint           `gorm:"not null;index" json:"team_id"`
	Status     PingStatus     `gorm:"type:varchar(20);default:'pending'" json:"status"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`

	// Response data
	ResponseMessage *string `json:"response_message"` // Quick response text from recipient

	// Re-ping tracking
	RemindedAt *time.Time `json:"reminded_at"` // When a re-ping was sent

	// Expiration (60 minutes from creation)
	ExpiresAt time.Time `gorm:"not null;index" json:"expires_at"`

	// Relationships
	FromUser User `gorm:"foreignKey:FromUserID" json:"from_user,omitempty"`
	ToUser   User `gorm:"foreignKey:ToUserID" json:"to_user,omitempty"`
	Team     Team `gorm:"foreignKey:TeamID" json:"team,omitempty"`
}

// BeforeCreate hook to set default status and expiration time
func (p *Ping) BeforeCreate(tx *gorm.DB) error {
	if p.Status == "" {
		p.Status = PingPending
	}
	if p.ExpiresAt.IsZero() {
		// Set expiration to 60 minutes from creation
		p.ExpiresAt = time.Now().Add(60 * time.Minute)
	}
	return nil
}
