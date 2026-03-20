package domain

import "errors"

// Domain errors
var (
	ErrAppointmentNotFound    = errors.New("appointment not found")
	ErrInvalidTimeRange       = errors.New("end time must be after start time")
	ErrInvalidTitle           = errors.New("title cannot be empty")
	ErrInvalidPriority        = errors.New("priority must be between 1 and 10")
	ErrMissingRecurrenceRule  = errors.New("recurring appointments must have a recurrence rule")
	ErrSchedulingConflict     = errors.New("scheduling conflict detected")
	ErrConcurrentModification = errors.New("appointment was modified by another user")
	ErrInvalidRecurrenceRule  = errors.New("invalid recurrence rule format")
	ErrUnauthorizedAccess     = errors.New("unauthorized access to appointment")
)
