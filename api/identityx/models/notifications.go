package models

import (
	"encoding/json"
	"time"
	"uuid"
)

type NotificationCategory string

const (
	NotificationCategoryInfo   NotificationCategory = "info"
	NotificationCategoryAction NotificationCategory = "action"
	NotificationCategoryAlert  NotificationCategory = "alert"
)

// @ An in-app notification.
type Notification struct {
	ID          uuid.UUID            `json:"id"`
	ActorID     uuid.UUID            `json:"actor_id"`
	Kind        string               `json:"kind"`
	Category    NotificationCategory `json:"category"`
	Payload     json.RawMessage      `json:"payload"`
	ReferenceID *uuid.UUID           `json:"reference_id"`
	ReadAt      *time.Time           `json:"read_at"`
	CreatedAt   time.Time            `json:"created_at"`
}

// @ Paginated notifications list with total unread count.
type NotificationList struct {
	Items       []Notification `json:"items"`
	UnreadCount int            `json:"unread_count"`
}

type ListNotificationsInput struct {
	Unread *bool
	Kind   *string
	Limit  *int
	Offset *int
}
