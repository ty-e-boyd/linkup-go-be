package models

import (
	"time"
)

// NotificationSettings stores user notification preferences
type NotificationSettings struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	UserID uint `gorm:"uniqueIndex;not null" json:"user_id"`

	// Non-configurable (always true)
	NotifyOnPingReceived bool `gorm:"default:true;not null" json:"notify_on_ping_received"`
	NotifyOnPingAccepted bool `gorm:"default:true;not null" json:"notify_on_ping_accepted"`

	// Configurable preferences
	NotifyOnPingRejected bool `gorm:"default:false;not null" json:"notify_on_ping_rejected"`
	NotifyOnPingExpired  bool `gorm:"default:false;not null" json:"notify_on_ping_expired"`
	NotifyOnReping       bool `gorm:"default:false;not null" json:"notify_on_reping"`
	NotifyOnStatusChange bool `gorm:"default:false;not null" json:"notify_on_status_change"`
}
