package ports

import (
	"context"
	"time"

	"appointment-service/internal/core/domain"

	"github.com/google/uuid"
)

type AppointmentService interface {
	CreateAppointment(ctx context.Context, appointment *domain.Appointment, allowOverride bool) (*domain.ConflictResult, error)

	GetAppointment(ctx context.Context, id uuid.UUID) (*domain.Appointment, error)

	ListAppointments(ctx context.Context, userID uuid.UUID, startFrom, endUntil *time.Time) ([]*domain.Appointment, error)

	DeleteAppointment(ctx context.Context, id uuid.UUID, deleteSeries bool) error

	CheckAvailability(ctx context.Context, userID uuid.UUID, start, end time.Time, excludeID *uuid.UUID) (*domain.ConflictResult, error)

	UpdateAppointment(ctx context.Context, appointment *domain.Appointment, allowOverride bool) (*domain.ConflictResult, error)
}
