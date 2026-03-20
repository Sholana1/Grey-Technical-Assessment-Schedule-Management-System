package services

import (
	"context"
	"fmt"
	"time"

	"appointment-service/internal/core/domain"
	"appointment-service/internal/core/ports"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
)

type appointmentService struct {
	repo      ports.AppointmentRepository
	lock      ports.DistributedLock
	publisher ports.EventPublisher
	tracer    trace.Tracer
}

func NewAppointmentService(
	repo ports.AppointmentRepository,
	lock ports.DistributedLock,
	publisher ports.EventPublisher,
	tracer trace.Tracer,
) ports.AppointmentService {
	return &appointmentService{
		repo:      repo,
		lock:      lock,
		publisher: publisher,
		tracer:    tracer,
	}
}

func (s *appointmentService) CreateAppointment(
	ctx context.Context,
	appointment *domain.Appointment,
	allowOverride bool,
) (*domain.ConflictResult, error) {
	ctx, span := s.tracer.Start(ctx, "AppointmentService.CreateAppointment")
	defer span.End()

	if err := appointment.Validate(); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	appointment.ID = uuid.New()
	now := time.Now()
	appointment.CreatedAt = now
	appointment.UpdatedAt = now

	lockToken, err := s.lock.AcquireUserLock(ctx, appointment.UserID, 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer s.lock.ReleaseUserLock(ctx, appointment.UserID, lockToken)

	conflicts, err := s.repo.FindConflicts(ctx, appointment.UserID, appointment.StartTime, appointment.EndTime, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to check conflicts: %w", err)
	}

	result := &domain.ConflictResult{
		HasConflict: len(conflicts) > 0,
		Conflicts:   conflicts,
	}

	if result.HasConflict {
		canOverride := true
		overrideTargets := make([]*domain.Appointment, 0)

		for _, conflict := range conflicts {
			if !appointment.CanOverride(conflict) {
				canOverride = false
				break
			}
			overrideTargets = append(overrideTargets, conflict)
		}

		result.CanOverride = canOverride && allowOverride
		result.OverrideTargets = overrideTargets

		if !result.CanOverride {
			// Publish conflict event
			s.publisher.Publish(ctx, ports.AppointmentEvent{
				Type:        ports.EventConflictDetected,
				Appointment: appointment,
				Timestamp:   time.Now(),
				Metadata: map[string]string{
					"conflict_count": fmt.Sprintf("%d", len(conflicts)),
				},
			})
			return result, domain.ErrSchedulingConflict
		}

		for _, target := range overrideTargets {
			if err := s.repo.Delete(ctx, target.ID); err != nil {
				return nil, fmt.Errorf("failed to override appointment %s: %w", target.ID, err)
			}
			s.publisher.Publish(ctx, ports.AppointmentEvent{
				Type:        ports.EventOverrideOccurred,
				Appointment: target,
				Timestamp:   time.Now(),
				Metadata: map[string]string{
					"overridden_by": appointment.ID.String(),
					"reason":        "priority_override",
				},
			})
		}
	}

	if err := s.repo.Create(ctx, appointment); err != nil {
		return nil, fmt.Errorf("failed to create appointment: %w", err)
	}

	s.publisher.Publish(ctx, ports.AppointmentEvent{
		Type:        ports.EventAppointmentCreated,
		Appointment: appointment,
		Timestamp:   time.Now(),
	})

	return result, nil
}

func (s *appointmentService) GetAppointment(ctx context.Context, id uuid.UUID) (*domain.Appointment, error) {
	ctx, span := s.tracer.Start(ctx, "AppointmentService.GetAppointment")
	defer span.End()

	appointment, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return appointment, nil
}

func (s *appointmentService) ListAppointments(
	ctx context.Context,
	userID uuid.UUID,
	startFrom, endUntil *time.Time,
) ([]*domain.Appointment, error) {
	ctx, span := s.tracer.Start(ctx, "AppointmentService.ListAppointments")
	defer span.End()

	filter := domain.AppointmentFilter{
		UserID: &userID,
	}
	if startFrom != nil {
		filter.StartFrom = startFrom
	}
	if endUntil != nil {
		filter.EndUntil = endUntil
	}

	return s.repo.List(ctx, filter)
}

func (s *appointmentService) DeleteAppointment(ctx context.Context, id uuid.UUID, deleteSeries bool) error {
	ctx, span := s.tracer.Start(ctx, "AppointmentService.DeleteAppointment")
	defer span.End()

	appointment, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	lockToken, err := s.lock.AcquireUserLock(ctx, appointment.UserID, 10*time.Second)
	if err != nil {
		return fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer s.lock.ReleaseUserLock(ctx, appointment.UserID, lockToken)

	if deleteSeries && appointment.ParentID != nil {
		if err := s.repo.DeleteByParentID(ctx, *appointment.ParentID); err != nil {
			return err
		}
	} else {
		if err := s.repo.Delete(ctx, id); err != nil {
			return err
		}
	}

	s.publisher.Publish(ctx, ports.AppointmentEvent{
		Type:        ports.EventAppointmentDeleted,
		Appointment: appointment,
		Timestamp:   time.Now(),
		Metadata: map[string]string{
			"delete_series": fmt.Sprintf("%v", deleteSeries),
		},
	})

	return nil
}

func (s *appointmentService) CheckAvailability(
	ctx context.Context,
	userID uuid.UUID,
	start, end time.Time,
	excludeID *uuid.UUID,
) (*domain.ConflictResult, error) {
	ctx, span := s.tracer.Start(ctx, "AppointmentService.CheckAvailability")
	defer span.End()

	conflicts, err := s.repo.FindConflicts(ctx, userID, start, end, excludeID)
	if err != nil {
		return nil, err
	}

	return &domain.ConflictResult{
		HasConflict: len(conflicts) > 0,
		Conflicts:   conflicts,
	}, nil
}

func (s *appointmentService) UpdateAppointment(
	ctx context.Context,
	appointment *domain.Appointment,
	allowOverride bool,
) (*domain.ConflictResult, error) {
	ctx, span := s.tracer.Start(ctx, "AppointmentService.UpdateAppointment")
	defer span.End()

	if err := appointment.Validate(); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	existing, err := s.repo.GetByID(ctx, appointment.ID)
	if err != nil {
		return nil, err
	}

	lockToken, err := s.lock.AcquireUserLock(ctx, existing.UserID, 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer s.lock.ReleaseUserLock(ctx, existing.UserID, lockToken)

	appointment.UpdatedAt = time.Now()
	appointment.CreatedAt = existing.CreatedAt
	appointment.UserID = existing.UserID

	conflicts, err := s.repo.FindConflicts(ctx, appointment.UserID, appointment.StartTime, appointment.EndTime, &appointment.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to check conflicts: %w", err)
	}

	result := &domain.ConflictResult{
		HasConflict: len(conflicts) > 0,
		Conflicts:   conflicts,
	}

	if result.HasConflict {
		canOverride := true
		overrideTargets := make([]*domain.Appointment, 0)

		for _, conflict := range conflicts {
			if !appointment.CanOverride(conflict) {
				canOverride = false
				break
			}
			overrideTargets = append(overrideTargets, conflict)
		}

		result.CanOverride = canOverride && allowOverride
		result.OverrideTargets = overrideTargets

		if !result.CanOverride {
			s.publisher.Publish(ctx, ports.AppointmentEvent{
				Type:        ports.EventConflictDetected,
				Appointment: appointment,
				Timestamp:   time.Now(),
				Metadata: map[string]string{
					"operation": "update",
				},
			})
			return result, domain.ErrSchedulingConflict
		}

		for _, target := range overrideTargets {
			if err := s.repo.Delete(ctx, target.ID); err != nil {
				return nil, fmt.Errorf("failed to override appointment %s: %w", target.ID, err)
			}
			s.publisher.Publish(ctx, ports.AppointmentEvent{
				Type:        ports.EventOverrideOccurred,
				Appointment: target,
				Timestamp:   time.Now(),
				Metadata: map[string]string{
					"overridden_by": appointment.ID.String(),
					"reason":        "update_priority_override",
				},
			})
		}
	}

	if err := s.repo.Update(ctx, appointment); err != nil {
		return nil, fmt.Errorf("failed to update appointment: %w", err)
	}

	s.publisher.Publish(ctx, ports.AppointmentEvent{
		Type:        ports.EventAppointmentUpdated,
		Appointment: appointment,
		Timestamp:   time.Now(),
	})

	return result, nil
}
