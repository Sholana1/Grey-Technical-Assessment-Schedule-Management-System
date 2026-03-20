package ports

import (
	"context"
	"time"

	"appointment-service/internal/core/domain"
)

type EventType string

const (
	EventAppointmentCreated EventType = "APPOINTMENT_CREATED"
	EventAppointmentUpdated EventType = "APPOINTMENT_UPDATED"
	EventAppointmentDeleted EventType = "APPOINTMENT_DELETED"
	EventConflictDetected   EventType = "CONFLICT_DETECTED"
	EventOverrideOccurred   EventType = "OVERRIDE_OCCURRED"
)

type AppointmentEvent struct {
	Type        EventType           `json:"type"`
	Appointment *domain.Appointment `json:"appointment"`
	Timestamp   time.Time           `json:"timestamp"`
	Metadata    map[string]string   `json:"metadata,omitempty"`
}

type EventPublisher interface {
	Publish(ctx context.Context, event AppointmentEvent) error

	PublishBatch(ctx context.Context, events []AppointmentEvent) error

	Close() error
}

type EventConsumer interface {
	Subscribe(eventTypes []EventType, handler EventHandler) error
	Start(ctx context.Context) error
	Close() error
}

// EventHandler processes events
type EventHandler func(ctx context.Context, event AppointmentEvent) error
