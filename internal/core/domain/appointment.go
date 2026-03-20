package domain

import (
	"time"

	"github.com/google/uuid"
)

type Appointment struct {
	ID             uuid.UUID  `json:"id" db:"id"`
	UserID         uuid.UUID  `json:"user_id" db:"user_id"`
	Title          string     `json:"title" db:"title"`
	Description    string     `json:"description" db:"description"`
	StartTime      time.Time  `json:"start_time" db:"start_time"`
	EndTime        time.Time  `json:"end_time" db:"end_time"`
	Location       string     `json:"location" db:"location"`
	Priority       int        `json:"priority" db:"priority"`
	IsRecurring    bool       `json:"is_recurring" db:"is_recurring"`
	RecurrenceRule *string    `json:"recurrence_rule,omitempty" db:"recurrence_rule"`
	ParentID       *uuid.UUID `json:"parent_id,omitempty" db:"parent_id"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at" db:"updated_at"`
}

func (a *Appointment) IsConflictingWith(other *Appointment) bool {
	if a.ID == other.ID {
		return false
	}

	if a.UserID != other.UserID {
		return false
	}
	return a.StartTime.Before(other.EndTime) && a.EndTime.After(other.StartTime)
}

func (a *Appointment) Duration() time.Duration {
	return a.EndTime.Sub(a.StartTime)
}

func (a *Appointment) Validate() error {
	if a.Title == "" {
		return ErrInvalidTitle
	}
	if a.EndTime.Before(a.StartTime) || a.EndTime.Equal(a.StartTime) {
		return ErrInvalidTimeRange
	}
	if a.Priority < 1 || a.Priority > 10 {
		return ErrInvalidPriority
	}
	if a.IsRecurring && (a.RecurrenceRule == nil || *a.RecurrenceRule == "") {
		return ErrMissingRecurrenceRule
	}
	return nil
}

func (a *Appointment) CanOverride(other *Appointment) bool {
	return a.Priority > other.Priority
}

type AppointmentFilter struct {
	UserID      *uuid.UUID
	StartFrom   *time.Time
	EndUntil    *time.Time
	Location    *string
	IsRecurring *bool
}

type ConflictResult struct {
	HasConflict     bool
	Conflicts       []*Appointment
	CanOverride     bool
	OverrideTargets []*Appointment
}

type RecurrenceType string

const (
	RecurrenceDaily   RecurrenceType = "DAILY"
	RecurrenceWeekly  RecurrenceType = "WEEKLY"
	RecurrenceMonthly RecurrenceType = "MONTHLY"
	RecurrenceYearly  RecurrenceType = "YEARLY"
)

type RecurrenceRule struct {
	Type      RecurrenceType
	Interval  int
	Count     *int
	Until     *time.Time
	ByWeekday []int
}
