package models

import (
	"time"

	"gorm.io/gorm"
)

// Team represents a group of users who can ping each other
type Team struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Name      string         `gorm:"not null" json:"name"`
	AdminID   uint           `gorm:"not null" json:"admin_id"`
	IconURL   *string        `json:"icon_url"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// Relationships
	Admin   User         `gorm:"foreignKey:AdminID" json:"admin,omitempty"`
	Members []TeamMember `gorm:"foreignKey:TeamID" json:"members,omitempty"`
	Pings   []Ping       `gorm:"foreignKey:TeamID" json:"pings,omitempty"`
}
