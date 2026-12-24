package models

import (
	"slices"
	"time"
)

const (
	AssistanceServiceBus    = "bus"
	AssistanceServiceLounge = "lounge"

	AssistanceTypeWalking    = "walking"
	AssistanceTypeWheelchair = "wheelchair"
	AssistanceTypeBoarding   = "boarding"
	AssistanceTypeVision     = "vision"
	AssistanceTypeHearing    = "hearing"
	AssistanceTypeOther      = "other"

	AssistanceStatusDraft          = "draft"
	AssistanceStatusRequested      = "requested"
	AssistanceStatusAcknowledged   = "acknowledged"
	AssistanceStatusInProgress     = "in_progress"
	AssistanceStatusCompleted      = "completed"
	AssistanceStatusUnableToAssist = "unable_to_assist"
	AssistanceStatusCancelled      = "cancelled"
	AssistanceStatusExpired        = "expired"

	AssistanceActorRoleConductor = "conductor"
)

// AssistanceRequestDTO represents a confirmed bus assistance request returned to staff clients.
// Excludes lounge_guest_position, assigned_staff_id, price_paid, and pricing_plan_id.
type AssistanceRequestDTO struct {
	ID               string     `json:"id" db:"id"`
	ScheduledTripID  string     `json:"scheduled_trip_id" db:"scheduled_trip_id"`
	TripSeatID       *string    `json:"trip_seat_id,omitempty" db:"trip_seat_id"`
	BusBookingSeatID string     `json:"bus_booking_seat_id" db:"bus_booking_seat_id"`
	AssistanceType   string     `json:"assistance_type" db:"assistance_type"`
	Notes            *string    `json:"notes,omitempty" db:"notes"`
	Status           string     `json:"status" db:"status"`
	AllowedActions   []string   `json:"allowed_actions" db:"-"`
	UpdatedAt        time.Time  `json:"updated_at" db:"updated_at"`
	CompletedAt      *time.Time `json:"completed_at,omitempty" db:"completed_at"`
}

// AssistanceStatusEventDTO represents an append-only status audit event.
type AssistanceStatusEventDTO struct {
	ID             int64     `json:"id" db:"id"`
	RequestID      string    `json:"request_id" db:"request_id"`
	PreviousStatus *string   `json:"previous_status,omitempty" db:"previous_status"`
	NewStatus      string    `json:"new_status" db:"new_status"`
	UpdatedBy      *string   `json:"updated_by,omitempty" db:"updated_by"`
	UpdatedByRole  string    `json:"updated_by_role" db:"updated_by_role"`
	Notes          *string   `json:"notes,omitempty" db:"notes"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
}

// UpdateAssistanceStatusRequest represents a staff status transition payload.
type UpdateAssistanceStatusRequest struct {
	ExpectedStatus string  `json:"expected_status"`
	NewStatus      string  `json:"new_status" binding:"required"`
	Notes          *string `json:"notes"`
}

// AllowedBusAssistanceActions returns permitted next statuses for the given staff role and current status.
// Only verified assigned conductors can mutate assistance status; drivers have read-only access.
func AllowedBusAssistanceActions(staffType StaffType, currentStatus string) []string {
	if staffType != StaffTypeConductor {
		return []string{}
	}

	switch currentStatus {
	case AssistanceStatusRequested:
		return []string{AssistanceStatusAcknowledged, AssistanceStatusUnableToAssist}
	case AssistanceStatusAcknowledged:
		return []string{AssistanceStatusInProgress, AssistanceStatusUnableToAssist}
	case AssistanceStatusInProgress:
		return []string{AssistanceStatusCompleted, AssistanceStatusUnableToAssist}
	default:
		return []string{}
	}
}

// IsValidBusAssistanceTransition checks whether a conductor transition from currentStatus to newStatus is allowed.
func IsValidBusAssistanceTransition(currentStatus, newStatus string) bool {
	return slices.Contains(AllowedBusAssistanceActions(StaffTypeConductor, currentStatus), newStatus)
}
