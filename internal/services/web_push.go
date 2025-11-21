package services

import (
	"encoding/json"
	"fmt"
	"log"

	"linkup/internal/models"
)

// WebPushService handles web push notifications
type WebPushService struct {
	vapidPublicKey  string
	vapidPrivateKey string
	vapidSubject    string
	enabled         bool
}

// WebPushPayload represents the push notification payload
type WebPushPayload struct {
	Title string                 `json:"title"`
	Body  string                 `json:"body"`
	Icon  string                 `json:"icon"`
	Badge string                 `json:"badge"`
	Data  map[string]interface{} `json:"data"`
}

func NewWebPushService(vapidPublicKey, vapidPrivateKey, vapidSubject string) *WebPushService {
	enabled := vapidPublicKey != "" && vapidPrivateKey != "" && vapidSubject != ""
	if !enabled {
		log.Println("Web Push: VAPID keys not configured, web push disabled")
	}

	return &WebPushService{
		vapidPublicKey:  vapidPublicKey,
		vapidPrivateKey: vapidPrivateKey,
		vapidSubject:    vapidSubject,
		enabled:         enabled,
	}
}

// SendPush sends a web push notification to a subscription
func (s *WebPushService) SendPush(subscription models.WebPushSubscription, title, body string, data map[string]interface{}) error {
	if !s.enabled {
		log.Printf("Web Push: Skipping push (disabled) - Title: %s", title)
		return nil
	}

	// Create payload
	payload := WebPushPayload{
		Title: title,
		Body:  body,
		Icon:  "/icon.png",
		Badge: "/badge.png",
		Data:  data,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	// TODO: Integrate with actual web push library (github.com/SherClockHolmes/webpush-go)
	// For now, log to console for development
	log.Printf(`
========================================
WEB PUSH NOTIFICATION
========================================
Endpoint: %s
Title: %s
Body: %s
Data: %+v

Payload: %s
========================================
`, subscription.Endpoint[:50]+"...", title, body, data, string(payloadJSON))

	// TODO: Replace with actual web push send
	/*
		// Example implementation with webpush-go:
		import "github.com/SherClockHolmes/webpush-go"

		// Decode keys
		subKeys := &webpush.Keys{
			Auth:   subscription.Auth,
			P256dh: subscription.P256dh,
		}

		// Create subscription
		sub := &webpush.Subscription{
			Endpoint: subscription.Endpoint,
			Keys:     *subKeys,
		}

		// Send notification
		resp, err := webpush.SendNotification(payloadJSON, sub, &webpush.Options{
			Subscriber:      s.vapidSubject,
			VAPIDPublicKey:  s.vapidPublicKey,
			VAPIDPrivateKey: s.vapidPrivateKey,
			TTL:             30,
		})

		if err != nil {
			return fmt.Errorf("failed to send web push: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode == 410 || resp.StatusCode == 404 {
			// Subscription expired or not found
			return fmt.Errorf("subscription expired")
		}

		if resp.StatusCode != 201 {
			return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
		}
	*/

	return nil
}

// GetVAPIDPublicKey returns the VAPID public key for client subscription
func (s *WebPushService) GetVAPIDPublicKey() string {
	return s.vapidPublicKey
}
