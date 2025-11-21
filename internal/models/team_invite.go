package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TeamInvite represents an invitation to join a team
type TeamInvite struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TeamID    uint      `gorm:"not null;index" json:"team_id"`
	Email     string    `gorm:"not null;index" json:"email"`
	Token     string    `gorm:"uniqueIndex;not null" json:"-"`
	ExpiresAt time.Time `gorm:"not null;index" json:"expires_at"`
	Used      bool      `gorm:"default:false" json:"used"`
	CreatedAt time.Time `json:"created_at"`

	// Relationships
	Team Team `gorm:"foreignKey:TeamID" json:"team,omitempty"`
}

// BeforeCreate hook to generate a unique token
func (ti *TeamInvite) BeforeCreate(tx *gorm.DB) error {
	if ti.Token == "" {
		ti.Token = uuid.New().String()
	}
	if ti.ExpiresAt.IsZero() {
		// Invites expire after 7 days
		ti.ExpiresAt = time.Now().Add(7 * 24 * time.Hour)
	}
	return nil
}

// IsExpired checks if the invite has expired
func (ti *TeamInvite) IsExpired() bool {
	return time.Now().After(ti.ExpiresAt)
}

// IsValid checks if the invite can be used
func (ti *TeamInvite) IsValid() bool {
	return !ti.Used && !ti.IsExpired()
}
