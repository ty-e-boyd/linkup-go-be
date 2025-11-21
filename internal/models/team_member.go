package models

import (
	"time"
)

// TeamMember represents the many-to-many relationship between users and teams
type TeamMember struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TeamID    uint      `gorm:"not null;index:idx_team_user" json:"team_id"`
	UserID    uint      `gorm:"not null;index:idx_team_user" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`

	// Relationships
	Team Team `gorm:"foreignKey:TeamID" json:"team,omitempty"`
	User User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}
