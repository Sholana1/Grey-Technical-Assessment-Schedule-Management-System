package ports

import (
	"context"
	"time"

	"appointment-service/internal/core/domain"

	"github.com/google/uuid"
)

// AppointmentRepository defines the interface for appointment data access
type AppointmentRepository interface {
	Create(ctx context.Context, appointment *domain.Appointment) error

	GetByID(ctx context.Context, id uuid.UUID) (*domain.Appointment, error)

	List(ctx context.Context, filter domain.AppointmentFilter) ([]*domain.Appointment, error)

	Update(ctx context.Context, appointment *domain.Appointment) error

	Delete(ctx context.Context, id uuid.UUID) error

	DeleteByParentID(ctx context.Context, parentID uuid.UUID) error

	FindConflicts(ctx context.Context, userID uuid.UUID, start, end time.Time, excludeID *uuid.UUID) ([]*domain.Appointment, error)

	GetOverlappingAppointments(ctx context.Context, userID uuid.UUID, start, end time.Time) ([]*domain.Appointment, error)
}
