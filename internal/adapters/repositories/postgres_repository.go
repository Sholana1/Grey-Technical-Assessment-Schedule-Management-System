package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"appointment-service/internal/core/domain"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type PostgresRepository struct {
	db *sql.DB
}

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) Create(ctx context.Context, appointment *domain.Appointment) error {
	query := `
		INSERT INTO appointments (id, user_id, title, description, start_time, end_time, location, priority, is_recurring, recurrence_rule, parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`

	_, err := r.db.ExecContext(ctx, query,
		appointment.ID,
		appointment.UserID,
		appointment.Title,
		appointment.Description,
		appointment.StartTime,
		appointment.EndTime,
		appointment.Location,
		appointment.Priority,
		appointment.IsRecurring,
		appointment.RecurrenceRule,
		appointment.ParentID,
		appointment.CreatedAt,
		appointment.UpdatedAt,
	)

	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			return errors.New("appointment with this ID already exists")
		}
		return fmt.Errorf("failed to create appointment: %w", err)
	}

	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Appointment, error) {
	query := `
		SELECT id, user_id, title, description, start_time, end_time, location, priority, is_recurring, recurrence_rule, parent_id, created_at, updated_at
		FROM appointments
		WHERE id = $1
	`

	appointment := &domain.Appointment{}
	var recurrenceRule sql.NullString
	var parentID sql.NullString

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&appointment.ID,
		&appointment.UserID,
		&appointment.Title,
		&appointment.Description,
		&appointment.StartTime,
		&appointment.EndTime,
		&appointment.Location,
		&appointment.Priority,
		&appointment.IsRecurring,
		&recurrenceRule,
		&parentID,
		&appointment.CreatedAt,
		&appointment.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrAppointmentNotFound
		}
		return nil, fmt.Errorf("failed to get appointment: %w", err)
	}

	if recurrenceRule.Valid {
		appointment.RecurrenceRule = &recurrenceRule.String
	}
	if parentID.Valid {
		pid, _ := uuid.Parse(parentID.String)
		appointment.ParentID = &pid
	}

	return appointment, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter domain.AppointmentFilter) ([]*domain.Appointment, error) {
	query := `
		SELECT id, user_id, title, description, start_time, end_time, location, priority, is_recurring, recurrence_rule, parent_id, created_at, updated_at
		FROM appointments
		WHERE 1=1
	`
	args := []interface{}{}
	argCount := 0

	if filter.UserID != nil {
		argCount++
		query += fmt.Sprintf(" AND user_id = $%d", argCount)
		args = append(args, *filter.UserID)
	}

	if filter.StartFrom != nil {
		argCount++
		query += fmt.Sprintf(" AND end_time > $%d", argCount)
		args = append(args, *filter.StartFrom)
	}

	if filter.EndUntil != nil {
		argCount++
		query += fmt.Sprintf(" AND start_time < $%d", argCount)
		args = append(args, *filter.EndUntil)
	}

	if filter.Location != nil {
		argCount++
		query += fmt.Sprintf(" AND location = $%d", argCount)
		args = append(args, *filter.Location)
	}

	if filter.IsRecurring != nil {
		argCount++
		query += fmt.Sprintf(" AND is_recurring = $%d", argCount)
		args = append(args, *filter.IsRecurring)
	}

	query += " ORDER BY start_time ASC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list appointments: %w", err)
	}
	defer rows.Close()

	return r.scanAppointments(rows)
}

func (r *PostgresRepository) Update(ctx context.Context, appointment *domain.Appointment) error {
	query := `
		UPDATE appointments
		SET title = $2, description = $3, start_time = $4, end_time = $5, location = $6, priority = $7, is_recurring = $8, recurrence_rule = $9, updated_at = $10
		WHERE id = $1
	`

	result, err := r.db.ExecContext(ctx, query,
		appointment.ID,
		appointment.Title,
		appointment.Description,
		appointment.StartTime,
		appointment.EndTime,
		appointment.Location,
		appointment.Priority,
		appointment.IsRecurring,
		appointment.RecurrenceRule,
		appointment.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to update appointment: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return domain.ErrAppointmentNotFound
	}

	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM appointments WHERE id = $1`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete appointment: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return domain.ErrAppointmentNotFound
	}

	return nil
}

func (r *PostgresRepository) DeleteByParentID(ctx context.Context, parentID uuid.UUID) error {
	query := `DELETE FROM appointments WHERE parent_id = $1 OR id = $1`
	_, err := r.db.ExecContext(ctx, query, parentID)
	return err
}

func (r *PostgresRepository) FindConflicts(ctx context.Context, userID uuid.UUID, start, end time.Time, excludeID *uuid.UUID) ([]*domain.Appointment, error) {
	query := `
		SELECT id, user_id, title, description, start_time, end_time, location, priority, is_recurring, recurrence_rule, parent_id, created_at, updated_at
		FROM appointments
		WHERE user_id = $1
		AND start_time < $3
		AND end_time > $2
	`
	args := []interface{}{userID, start, end}

	if excludeID != nil {
		query += " AND id != $4"
		args = append(args, *excludeID)
	}

	query += " ORDER BY start_time ASC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to find conflicts: %w", err)
	}
	defer rows.Close()

	return r.scanAppointments(rows)
}

func (r *PostgresRepository) GetOverlappingAppointments(ctx context.Context, userID uuid.UUID, start, end time.Time) ([]*domain.Appointment, error) {
	return r.FindConflicts(ctx, userID, start, end, nil)
}

func (r *PostgresRepository) scanAppointments(rows *sql.Rows) ([]*domain.Appointment, error) {
	var appointments []*domain.Appointment

	for rows.Next() {
		appointment := &domain.Appointment{}
		var recurrenceRule sql.NullString
		var parentID sql.NullString

		err := rows.Scan(
			&appointment.ID,
			&appointment.UserID,
			&appointment.Title,
			&appointment.Description,
			&appointment.StartTime,
			&appointment.EndTime,
			&appointment.Location,
			&appointment.Priority,
			&appointment.IsRecurring,
			&recurrenceRule,
			&parentID,
			&appointment.CreatedAt,
			&appointment.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan appointment: %w", err)
		}

		if recurrenceRule.Valid {
			appointment.RecurrenceRule = &recurrenceRule.String
		}
		if parentID.Valid {
			pid, _ := uuid.Parse(parentID.String)
			appointment.ParentID = &pid
		}

		appointments = append(appointments, appointment)
	}

	return appointments, rows.Err()
}

func InitDB(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS appointments (
		id UUID PRIMARY KEY,
		user_id UUID NOT NULL,
		title VARCHAR(255) NOT NULL,
		description TEXT,
		start_time TIMESTAMP WITH TIME ZONE NOT NULL,
		end_time TIMESTAMP WITH TIME ZONE NOT NULL,
		location VARCHAR(255),
		priority INTEGER DEFAULT 5,
		is_recurring BOOLEAN DEFAULT FALSE,
		recurrence_rule TEXT,
		parent_id UUID,
		created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
		updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
	);

	CREATE INDEX IF NOT EXISTS idx_appointments_user_id ON appointments(user_id);
	CREATE INDEX IF NOT EXISTS idx_appointments_time_range ON appointments(start_time, end_time);
	CREATE INDEX IF NOT EXISTS idx_appointments_user_time ON appointments(user_id, start_time, end_time);
	`

	_, err := db.Exec(schema)
	return err
}
