package models

import (
	"time"
)

// WebPushSubscription stores web push subscription data for a user
type WebPushSubscription struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	UserID uint `gorm:"index;not null" json:"user_id"`

	// Push subscription endpoint
	Endpoint string `gorm:"type:text;not null;uniqueIndex" json:"endpoint"`

	// Keys for encrypting push messages
	P256dh string `gorm:"type:text;not null" json:"p256dh"`
	Auth   string `gorm:"type:text;not null" json:"auth"`

	// Track if subscription is still valid
	Active bool `gorm:"default:true;not null" json:"active"`
}
