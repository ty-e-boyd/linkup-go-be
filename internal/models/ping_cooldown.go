package models

import (
	"time"
)

// PingCooldown tracks cooldown periods after ping rejection
type PingCooldown struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	FromUserID     uint      `gorm:"not null;index:idx_cooldown" json:"from_user_id"`
	ToUserID       uint      `gorm:"not null;index:idx_cooldown" json:"to_user_id"`
	CooldownUntil  time.Time `gorm:"not null;index" json:"cooldown_until"`
	CreatedAt      time.Time `json:"created_at"`

	// Relationships
	FromUser User `gorm:"foreignKey:FromUserID" json:"from_user,omitempty"`
	ToUser   User `gorm:"foreignKey:ToUserID" json:"to_user,omitempty"`
}

// IsActive checks if the cooldown is still active
func (pc *PingCooldown) IsActive() bool {
	return time.Now().Before(pc.CooldownUntil)
}
