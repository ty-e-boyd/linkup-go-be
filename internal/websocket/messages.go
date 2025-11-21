package websocket

import "time"

// Message types sent TO client

// PingReceivedMessage notifies user of incoming ping
type PingReceivedMessage struct {
	Type      string         `json:"type"` // "ping_received"
	PingID    uint           `json:"ping_id"`
	FromUser  UserInfo       `json:"from_user"`
	TeamID    uint           `json:"team_id"`
	CreatedAt time.Time      `json:"created_at"`
}

// PingConfirmedMessage notifies sender that ping was accepted
type PingConfirmedMessage struct {
	Type   string   `json:"type"` // "ping_confirmed"
	PingID uint     `json:"ping_id"`
	ByUser UserInfo `json:"by_user"`
}

// PingRejectedMessage notifies sender that ping was rejected
type PingRejectedMessage struct {
	Type            string  `json:"type"` // "ping_rejected"
	PingID          uint    `json:"ping_id"`
	ByUser          UserInfo `json:"by_user"`
	ResponseMessage *string `json:"response_message,omitempty"`
}

// PingCancelledMessage notifies recipient that ping was cancelled
type PingCancelledMessage struct {
	Type   string `json:"type"` // "ping_cancelled"
	PingID uint   `json:"ping_id"`
	Reason string `json:"reason"`
}

// StatusUpdatedMessage notifies team of status change
type StatusUpdatedMessage struct {
	Type          string  `json:"type"` // "status_updated"
	UserID        uint    `json:"user_id"`
	Status        string  `json:"status"`
	StatusMessage *string `json:"status_message,omitempty"`
}

// LinkUpMessage notifies user of Link Up status
type LinkUpMessage struct {
	Type            string   `json:"type"` // "link_up"
	WithUser        UserInfo `json:"with_user"`
	ClearInMinutes  int      `json:"clear_in_minutes"`
}

// LinkUpClearedMessage notifies users that Link Up ended
type LinkUpClearedMessage struct {
	Type     string   `json:"type"` // "link_up_cleared"
	WithUser UserInfo `json:"with_user"`
}

// InitialStateMessage sends initial data on connection
type InitialStateMessage struct {
	Type        string      `json:"type"` // "initial_state"
	ActivePings []PingInfo  `json:"active_pings"`
	TeamMembers []UserInfo  `json:"team_members"`
}

// UserInfo represents basic user information
type UserInfo struct {
	ID            uint    `json:"id"`
	Name          string  `json:"name"`
	Status        string  `json:"status"`
	StatusMessage *string `json:"status_message,omitempty"`
}

// PingInfo represents ping information
type PingInfo struct {
	ID        uint      `json:"id"`
	FromUser  UserInfo  `json:"from_user"`
	ToUser    UserInfo  `json:"to_user"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// Message types received FROM client

// ClientMessage represents any message from client
type ClientMessage struct {
	Type string `json:"type"`
}

// PongMessage is response to server ping
type PongMessage struct {
	Type string `json:"type"` // "pong"
}

// ErrorMessage notifies client of errors
type ErrorMessage struct {
	Type    string `json:"type"` // "error"
	Message string `json:"message"`
}
