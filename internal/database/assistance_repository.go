package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
	"github.com/smarttransit/sms-auth-backend/internal/models"
)

var (
	ErrAssistanceNotFound          = errors.New("assistance request not found")
	ErrAssistanceForbidden         = errors.New("staff is not authorized for this trip assistance")
	ErrAssistanceConflict          = errors.New("assistance status conflict")
	ErrInvalidAssistanceTransition = errors.New("invalid assistance status transition")
	ErrAssistanceValidation        = errors.New("invalid assistance status input")
)

// AssistanceConflictError carries the current canonical DTO on optimistic concurrency mismatch.
type AssistanceConflictError struct {
	Current *models.AssistanceRequestDTO
	Message string
}

func (e *AssistanceConflictError) Error() string {
	return e.Message
}

func (e *AssistanceConflictError) Unwrap() error {
	return ErrAssistanceConflict
}

// StaffTripAuthorization represents resolved staff identity and role for a scheduled trip.
type StaffTripAuthorization struct {
	UserID          string
	StaffID         string
	StaffType       models.StaffType
	ScheduledTripID string
}

// AssistanceRepository handles scoped database reads and atomic mutations for bus assistance requests.
type AssistanceRepository struct {
	db *sqlx.DB
}

// NewAssistanceRepository creates a new AssistanceRepository.
func NewAssistanceRepository(db *sqlx.DB) *AssistanceRepository {
	return &AssistanceRepository{db: db}
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// AuthorizeStaffForScheduledTrip verifies that userID belongs to a verified, currently employed staff member
// assigned to scheduledTripID (using the active_trips assignment when an active trip record exists).
func (r *AssistanceRepository) AuthorizeStaffForScheduledTrip(ctx context.Context, userID, scheduledTripID string) (*StaffTripAuthorization, error) {
	return authorizeStaffForTrip(ctx, r.db, userID, scheduledTripID)
}

func authorizeStaffForTrip(ctx context.Context, q queryRower, userID, scheduledTripID string) (*StaffTripAuthorization, error) {
	var staffID, staffTypeStr, verificationStatus string
	var isVerified bool
	staffQuery := `
		SELECT id, staff_type, is_verified, verification_status
		FROM public.bus_staff
		WHERE user_id = $1
		LIMIT 1
	`
	if err := q.QueryRowContext(ctx, staffQuery, userID).Scan(&staffID, &staffTypeStr, &isVerified, &verificationStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrAssistanceForbidden
		}
		return nil, fmt.Errorf("failed to resolve staff profile: %w", err)
	}

	if !isVerified || verificationStatus != string(models.StaffVerificationApproved) {
		return nil, ErrAssistanceForbidden
	}

	var employmentID string
	empQuery := `
		SELECT id
		FROM public.bus_staff_employment
		WHERE staff_id = $1
		  AND is_current = true
		  AND employment_status = 'active'
		LIMIT 1
	`
	if err := q.QueryRowContext(ctx, empQuery, staffID).Scan(&employmentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrAssistanceForbidden
		}
		return nil, fmt.Errorf("failed to verify staff employment: %w", err)
	}

	// Check live active_trips assignment first if one exists; fall back to scheduled_trips only when no active trip exists.
	var activeDriverID sql.NullString
	var activeConductorID sql.NullString
	activeQuery := `
		SELECT driver_id, conductor_id
		FROM public.active_trips
		WHERE scheduled_trip_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`
	activeErr := q.QueryRowContext(ctx, activeQuery, scheduledTripID).Scan(&activeDriverID, &activeConductorID)
	if activeErr == nil {
		assigned := (activeDriverID.Valid && activeDriverID.String == staffID) ||
			(activeConductorID.Valid && activeConductorID.String == staffID)
		if !assigned {
			return nil, ErrAssistanceForbidden
		}
		return &StaffTripAuthorization{
			UserID:          userID,
			StaffID:         staffID,
			StaffType:       models.StaffType(staffTypeStr),
			ScheduledTripID: scheduledTripID,
		}, nil
	}
	if !errors.Is(activeErr, sql.ErrNoRows) {
		return nil, fmt.Errorf("failed to verify active trip assignment: %w", activeErr)
	}

	var scheduledDriverID sql.NullString
	var scheduledConductorID sql.NullString
	scheduledQuery := `
		SELECT assigned_driver_id, assigned_conductor_id
		FROM public.scheduled_trips
		WHERE id = $1
		LIMIT 1
	`
	if err := q.QueryRowContext(ctx, scheduledQuery, scheduledTripID).Scan(&scheduledDriverID, &scheduledConductorID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrAssistanceNotFound
		}
		return nil, fmt.Errorf("failed to verify scheduled trip assignment: %w", err)
	}

	assigned := (scheduledDriverID.Valid && scheduledDriverID.String == staffID) ||
		(scheduledConductorID.Valid && scheduledConductorID.String == staffID)
	if !assigned {
		return nil, ErrAssistanceForbidden
	}

	return &StaffTripAuthorization{
		UserID:          userID,
		StaffID:         staffID,
		StaffType:       models.StaffType(staffTypeStr),
		ScheduledTripID: scheduledTripID,
	}, nil
}

// GetBusAssistanceByScheduledTrip returns confirmed bus assistance requests for a scheduled trip,
// joined strictly on canonical bus_booking_seats.id + scheduled_trip_id.
func (r *AssistanceRepository) GetBusAssistanceByScheduledTrip(ctx context.Context, scheduledTripID string, staffType models.StaffType) ([]models.AssistanceRequestDTO, error) {
	query := `
		SELECT a.id, a.scheduled_trip_id, a.trip_seat_id, a.bus_booking_seat_id,
		       a.assistance_type, a.notes, a.status, a.updated_at, a.completed_at
		FROM public.assistance_requests a
		JOIN public.bus_booking_seats s
		  ON s.id = a.bus_booking_seat_id
		 AND s.scheduled_trip_id = a.scheduled_trip_id
		 AND (a.trip_seat_id IS NULL OR s.trip_seat_id = a.trip_seat_id)
		JOIN public.trip_seats ts
		  ON ts.id = s.trip_seat_id
		 AND ts.scheduled_trip_id = a.scheduled_trip_id
		JOIN public.bus_bookings b
		  ON b.id = s.bus_booking_id
		 AND b.booking_id = a.booking_id
		 AND b.scheduled_trip_id = a.scheduled_trip_id
		WHERE a.service_type = 'bus'
		  AND a.scheduled_trip_id = $1
		  AND a.booking_id IS NOT NULL
		  AND a.consent_given_at IS NOT NULL
		  AND a.status IN ('requested','acknowledged','in_progress','completed','cancelled','unable_to_assist')
		ORDER BY s.id, a.id
	`

	requests := make([]models.AssistanceRequestDTO, 0)
	if err := r.db.SelectContext(ctx, &requests, query, scheduledTripID); err != nil {
		return nil, fmt.Errorf("failed to query assistance requests: %w", err)
	}

	for i := range requests {
		requests[i].AllowedActions = models.AllowedBusAssistanceActions(staffType, requests[i].Status)
	}

	return requests, nil
}

// UpdateStatusAtomic locks the assistance request, verifies trip assignment & conductor role,
// validates transition/notes, updates status, and inserts an append-only status event atomically.
func (r *AssistanceRepository) UpdateStatusAtomic(
	ctx context.Context,
	userID string,
	requestID string,
	input models.UpdateAssistanceStatusRequest,
) (*models.AssistanceRequestDTO, error) {
	newStatus := strings.TrimSpace(input.NewStatus)
	expectedStatus := strings.TrimSpace(input.ExpectedStatus)

	var trimmedNotes *string
	if input.Notes != nil {
		n := strings.TrimSpace(*input.Notes)
		if utf8.RuneCountInString(n) > 300 {
			return nil, fmt.Errorf("%w: notes must not exceed 300 characters", ErrAssistanceValidation)
		}
		if n != "" {
			trimmedNotes = &n
		}
	}

	if newStatus == models.AssistanceStatusUnableToAssist && trimmedNotes == nil {
		return nil, fmt.Errorf("%w: reason is required when marking unable_to_assist", ErrAssistanceValidation)
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var dto models.AssistanceRequestDTO
	var serviceType string
	var bookingID sql.NullString
	var consentGivenAt sql.NullTime
	var scheduledTripID sql.NullString
	var busBookingSeatID sql.NullString

	lockQuery := `
		SELECT id, scheduled_trip_id, trip_seat_id, bus_booking_seat_id,
		       assistance_type, notes, status, updated_at, completed_at,
		       service_type, booking_id, consent_given_at
		FROM public.assistance_requests
		WHERE id = $1
		FOR UPDATE
	`
	err = tx.QueryRowContext(ctx, lockQuery, requestID).Scan(
		&dto.ID, &scheduledTripID, &dto.TripSeatID, &busBookingSeatID,
		&dto.AssistanceType, &dto.Notes, &dto.Status, &dto.UpdatedAt, &dto.CompletedAt,
		&serviceType, &bookingID, &consentGivenAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrAssistanceNotFound
		}
		return nil, fmt.Errorf("failed to lock assistance request: %w", err)
	}

	// Never reveal non-bus, draft, or expired requests.
	if serviceType != models.AssistanceServiceBus ||
		!bookingID.Valid ||
		!consentGivenAt.Valid ||
		!scheduledTripID.Valid ||
		!busBookingSeatID.Valid ||
		dto.Status == models.AssistanceStatusDraft ||
		dto.Status == models.AssistanceStatusExpired {
		return nil, ErrAssistanceNotFound
	}
	dto.ScheduledTripID = scheduledTripID.String
	dto.BusBookingSeatID = busBookingSeatID.String

	authz, err := authorizeStaffForTrip(ctx, tx, userID, dto.ScheduledTripID)
	if err != nil {
		return nil, err
	}
	if authz.StaffType != models.StaffTypeConductor {
		return nil, ErrAssistanceForbidden
	}

	dto.AllowedActions = models.AllowedBusAssistanceActions(authz.StaffType, dto.Status)

	if expectedStatus != "" && expectedStatus != dto.Status {
		return nil, &AssistanceConflictError{
			Current: &dto,
			Message: fmt.Sprintf("assistance status changed from %s to %s", expectedStatus, dto.Status),
		}
	}

	if !models.IsValidBusAssistanceTransition(dto.Status, newStatus) {
		return nil, fmt.Errorf("%w: cannot transition from %s to %s", ErrInvalidAssistanceTransition, dto.Status, newStatus)
	}

	previousStatus := dto.Status
	updateQuery := `
		UPDATE public.assistance_requests
		SET status = $2::varchar,
		    updated_at = NOW(),
		    completed_at = CASE WHEN $2::varchar = 'completed' THEN NOW() ELSE completed_at END
		WHERE id = $1
		RETURNING updated_at, completed_at
	`
	if err := tx.QueryRowContext(ctx, updateQuery, dto.ID, newStatus).Scan(&dto.UpdatedAt, &dto.CompletedAt); err != nil {
		return nil, fmt.Errorf("failed to update assistance status: %w", err)
	}

	insertEventQuery := `
		INSERT INTO public.assistance_status_events (
			request_id, previous_status, new_status, updated_by, updated_by_role, notes
		) VALUES ($1, $2, $3, $4, $5, $6)
	`
	if _, err := tx.ExecContext(ctx, insertEventQuery, dto.ID, previousStatus, newStatus, userID, models.AssistanceActorRoleConductor, trimmedNotes); err != nil {
		return nil, fmt.Errorf("failed to insert assistance status event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit assistance status update: %w", err)
	}

	dto.Status = newStatus
	dto.AllowedActions = models.AllowedBusAssistanceActions(authz.StaffType, newStatus)
	return &dto, nil
}

// GetEventsByRequestID returns append-only status history for a confirmed bus assistance request.
func (r *AssistanceRepository) GetEventsByRequestID(ctx context.Context, userID, requestID string) ([]models.AssistanceStatusEventDTO, error) {
	var serviceType, status string
	var scheduledTripID, bookingID sql.NullString
	var consentGivenAt sql.NullTime

	scopeQuery := `
		SELECT service_type, scheduled_trip_id, booking_id, consent_given_at, status
		FROM public.assistance_requests
		WHERE id = $1
	`
	if err := r.db.QueryRowContext(ctx, scopeQuery, requestID).Scan(&serviceType, &scheduledTripID, &bookingID, &consentGivenAt, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrAssistanceNotFound
		}
		return nil, fmt.Errorf("failed to inspect assistance request scope: %w", err)
	}

	if serviceType != models.AssistanceServiceBus ||
		!scheduledTripID.Valid ||
		!bookingID.Valid ||
		!consentGivenAt.Valid ||
		status == models.AssistanceStatusDraft ||
		status == models.AssistanceStatusExpired {
		return nil, ErrAssistanceNotFound
	}

	if _, err := authorizeStaffForTrip(ctx, r.db, userID, scheduledTripID.String); err != nil {
		return nil, err
	}

	eventsQuery := `
		SELECT id, request_id, previous_status, new_status, updated_by, updated_by_role, notes, created_at
		FROM public.assistance_status_events
		WHERE request_id = $1
		ORDER BY created_at ASC, id ASC
	`
	events := make([]models.AssistanceStatusEventDTO, 0)
	if err := r.db.SelectContext(ctx, &events, eventsQuery, requestID); err != nil {
		return nil, fmt.Errorf("failed to fetch assistance events: %w", err)
	}

	return events, nil
}
