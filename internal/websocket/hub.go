package websocket

import (
	"encoding/json"
	"log"
	"sync"

	"gorm.io/gorm"
)

// Hub maintains active WebSocket connections and broadcasts messages
type Hub struct {
	// Registered clients by user ID
	clients map[uint]*Client

	// Register requests from clients
	register chan *Client

	// Unregister requests from clients
	unregister chan *Client

	// Broadcast messages to specific teams
	broadcast chan *BroadcastMessage

	// Database connection for fetching initial state
	db *gorm.DB

	// Mutex for thread-safe client map access
	mu sync.RWMutex
}

// BroadcastMessage represents a message to broadcast to specific teams
type BroadcastMessage struct {
	TeamIDs []uint
	Message interface{}
}

// StatusUpdateMessage represents a status change notification
type StatusUpdateMessage struct {
	Type          string  `json:"type"`
	UserID        uint    `json:"user_id"`
	Status        string  `json:"status"`
	StatusMessage *string `json:"status_message,omitempty"`
}

// PingMessage represents a ping notification
type PingMessage struct {
	Type       string `json:"type"`
	PingID     uint   `json:"ping_id"`
	FromUserID uint   `json:"from_user_id"`
	FromName   string `json:"from_name"`
	ToUserID   uint   `json:"to_user_id"`
}

// NewHub creates a new Hub
func NewHub(db *gorm.DB) *Hub {
	return &Hub{
		clients:    make(map[uint]*Client),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan *BroadcastMessage, 256),
		db:         db,
	}
}

// Run starts the hub's main loop
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client.UserID] = client
			h.mu.Unlock()
			log.Printf("WebSocket: User %d connected", client.UserID)

			// Send initial state to newly connected client
			go h.sendInitialState(client)

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client.UserID]; ok {
				delete(h.clients, client.UserID)
				close(client.send)
				log.Printf("WebSocket: User %d disconnected", client.UserID)
			}
			h.mu.Unlock()

		case message := <-h.broadcast:
			h.broadcastToTeams(message)
		}
	}
}

// broadcastToTeams sends a message to all users in the specified teams
func (h *Hub) broadcastToTeams(bm *BroadcastMessage) {
	// Convert message to JSON
	jsonData, err := json.Marshal(bm.Message)
	if err != nil {
		log.Printf("WebSocket: Failed to marshal message: %v", err)
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	// In a full implementation, you'd query the database for all team members
	// For now, we'll broadcast to all connected clients
	// TODO: Filter by team membership
	for userID, client := range h.clients {
		select {
		case client.send <- jsonData:
			// Message sent successfully
		default:
			// Client's send channel is full, close and remove
			close(client.send)
			delete(h.clients, userID)
			log.Printf("WebSocket: Removed slow client %d", userID)
		}
	}
}

// BroadcastToTeams sends a message to all members of specified teams
func (h *Hub) BroadcastToTeams(teamIDs []uint, message interface{}) {
	h.broadcast <- &BroadcastMessage{
		TeamIDs: teamIDs,
		Message: message,
	}
}

// SendToUser sends a message to a specific user
func (h *Hub) SendToUser(userID uint, message interface{}) {
	jsonData, err := json.Marshal(message)
	if err != nil {
		log.Printf("WebSocket: Failed to marshal message: %v", err)
		return
	}

	h.mu.RLock()
	client, ok := h.clients[userID]
	h.mu.RUnlock()

	if ok {
		select {
		case client.send <- jsonData:
			// Message sent
		default:
			// Channel full
			log.Printf("WebSocket: Failed to send to user %d, channel full", userID)
		}
	}
}

// GetConnectedUsers returns the count of connected users
func (h *Hub) GetConnectedUsers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// IsUserOnline checks if a user is currently connected via WebSocket
func (h *Hub) IsUserOnline(userID uint) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.clients[userID]
	return ok
}

// sendInitialState sends initial data to a newly connected client
func (h *Hub) sendInitialState(client *Client) {
	var activePings []PingInfo
	var teamMembers []UserInfo

	// Fetch active pings for this user
	var pings []struct {
		ID            uint
		FromUserID    uint
		FromUserName  string
		FromUserStatus string
		ToUserID      uint
		ToUserName    string
		ToUserStatus  string
		Status        string
		CreatedAt     string
	}

	h.db.Raw(`
		SELECT
			p.id,
			p.from_user_id,
			u1.name as from_user_name,
			u1.current_status as from_user_status,
			p.to_user_id,
			u2.name as to_user_name,
			u2.current_status as to_user_status,
			p.status,
			p.created_at
		FROM pings p
		JOIN users u1 ON p.from_user_id = u1.id
		JOIN users u2 ON p.to_user_id = u2.id
		WHERE (p.from_user_id = ? OR p.to_user_id = ?)
		AND p.status IN ('pending', 'confirmed')
		ORDER BY p.created_at DESC
	`, client.UserID, client.UserID).Scan(&pings)

	for _, p := range pings {
		activePings = append(activePings, PingInfo{
			ID: p.ID,
			FromUser: UserInfo{
				ID:     p.FromUserID,
				Name:   p.FromUserName,
				Status: p.FromUserStatus,
			},
			ToUser: UserInfo{
				ID:     p.ToUserID,
				Name:   p.ToUserName,
				Status: p.ToUserStatus,
			},
			Status: p.Status,
		})
	}

	// Fetch team members and their statuses
	var members []struct {
		ID            uint
		Name          string
		Status        string
		StatusMessage *string
	}

	h.db.Raw(`
		SELECT DISTINCT
			u.id,
			u.name,
			u.current_status as status,
			u.status_message
		FROM users u
		JOIN team_members tm ON u.id = tm.user_id
		WHERE tm.team_id IN (
			SELECT team_id
			FROM team_members
			WHERE user_id = ?
		)
		AND u.id != ?
	`, client.UserID, client.UserID).Scan(&members)

	for _, m := range members {
		teamMembers = append(teamMembers, UserInfo{
			ID:            m.ID,
			Name:          m.Name,
			Status:        m.Status,
			StatusMessage: m.StatusMessage,
		})
	}

	// Send initial state message
	initialState := InitialStateMessage{
		Type:        "initial_state",
		ActivePings: activePings,
		TeamMembers: teamMembers,
	}

	jsonData, err := json.Marshal(initialState)
	if err != nil {
		log.Printf("WebSocket: Failed to marshal initial state: %v", err)
		return
	}

	select {
	case client.send <- jsonData:
		log.Printf("WebSocket: Sent initial state to user %d", client.UserID)
	default:
		log.Printf("WebSocket: Failed to send initial state to user %d, channel full", client.UserID)
	}
}
