// Package model defines the core notification type shared across all packages.
package model

import "time"

// Notification is a single queued message with an ID, text, arrival time,
// and computed expiry.
type Notification struct {
	// ID is a unique identifier for this notification.
	ID string
	// Text is the notification payload (normally ≤10 words).
	Text string
	// ArrivedAt is the monotonic arrival timestamp.
	ArrivedAt time.Time
	// ExpiresAt is when this notification becomes stale (ArrivedAt + TTL).
	ExpiresAt time.Time
	// Source is the transport that submitted the notification ("mqtt" or "http").
	Source string
}

// Payload is the JSON request body used by both REST and MQTT.
type Payload struct {
	Text string `json:"text"`
}
