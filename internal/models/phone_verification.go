package models

import (
	"crypto/rand"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// PhoneVerification represents a phone verification code sent via SMS
type PhoneVerification struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;index" json:"user_id"`
	Phone     string    `gorm:"not null" json:"phone"`
	Code      string    `gorm:"not null" json:"-"` // Don't expose code in JSON
	ExpiresAt time.Time `gorm:"not null;index" json:"expires_at"`
	Verified  bool      `gorm:"default:false" json:"verified"`
	CreatedAt time.Time `json:"created_at"`

	// Relationships
	User User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

// BeforeCreate hook to generate a 6-digit verification code
func (pv *PhoneVerification) BeforeCreate(tx *gorm.DB) error {
	if pv.Code == "" {
		code, err := generateVerificationCode()
		if err != nil {
			return err
		}
		pv.Code = code
	}
	if pv.ExpiresAt.IsZero() {
		// Verification codes expire after 10 minutes
		pv.ExpiresAt = time.Now().Add(10 * time.Minute)
	}
	return nil
}

// IsExpired checks if the verification code has expired
func (pv *PhoneVerification) IsExpired() bool {
	return time.Now().After(pv.ExpiresAt)
}

// IsValid checks if the verification code can be used
func (pv *PhoneVerification) IsValid() bool {
	return !pv.Verified && !pv.IsExpired()
}

// generateVerificationCode creates a random 6-digit code
func generateVerificationCode() (string, error) {
	bytes := make([]byte, 3)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	// Convert to 6-digit code (000000-999999)
	code := int(bytes[0])<<16 | int(bytes[1])<<8 | int(bytes[2])
	code = code % 1000000
	return fmt.Sprintf("%06d", code), nil
}
