package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MagicLink represents a passwordless authentication token sent via email
type MagicLink struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    *uint     `json:"user_id"` // Nullable for new signups
	Email     string    `gorm:"not null;index" json:"email"`
	Token     string    `gorm:"uniqueIndex;not null" json:"-"` // Don't expose token in JSON
	ExpiresAt time.Time `gorm:"not null;index" json:"expires_at"`
	Used      bool      `gorm:"default:false" json:"used"`
	CreatedAt time.Time `json:"created_at"`

	// Relationships
	User *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

// BeforeCreate hook to generate a unique token
func (m *MagicLink) BeforeCreate(tx *gorm.DB) error {
	if m.Token == "" {
		m.Token = uuid.New().String()
	}
	if m.ExpiresAt.IsZero() {
		// Magic links expire after 15 minutes
		m.ExpiresAt = time.Now().Add(15 * time.Minute)
	}
	return nil
}

// IsExpired checks if the magic link has expired
func (m *MagicLink) IsExpired() bool {
	return time.Now().After(m.ExpiresAt)
}

// IsValid checks if the magic link can be used
func (m *MagicLink) IsValid() bool {
	return !m.Used && !m.IsExpired()
}
