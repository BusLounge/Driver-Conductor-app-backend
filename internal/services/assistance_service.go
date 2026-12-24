package services

import (
	"context"

	"github.com/smarttransit/sms-auth-backend/internal/database"
	"github.com/smarttransit/sms-auth-backend/internal/models"
)

// AssistanceService coordinates bus assistance queries and status updates.
type AssistanceService struct {
	repo *database.AssistanceRepository
}

// NewAssistanceService creates a new AssistanceService.
func NewAssistanceService(repo *database.AssistanceRepository) *AssistanceService {
	return &AssistanceService{repo: repo}
}

// ListForScheduledTrip authorizes the staff member and returns confirmed bus assistance requests for the trip.
func (s *AssistanceService) ListForScheduledTrip(ctx context.Context, userID, scheduledTripID string) ([]models.AssistanceRequestDTO, error) {
	authz, err := s.repo.AuthorizeStaffForScheduledTrip(ctx, userID, scheduledTripID)
	if err != nil {
		return nil, err
	}
	return s.repo.GetBusAssistanceByScheduledTrip(ctx, scheduledTripID, authz.StaffType)
}

// UpdateStatus validates and commits a conductor assistance status update atomically.
func (s *AssistanceService) UpdateStatus(
	ctx context.Context,
	userID string,
	requestID string,
	input models.UpdateAssistanceStatusRequest,
) (*models.AssistanceRequestDTO, error) {
	return s.repo.UpdateStatusAtomic(ctx, userID, requestID, input)
}

// ListEvents returns append-only status history for an authorized bus assistance request.
func (s *AssistanceService) ListEvents(ctx context.Context, userID, requestID string) ([]models.AssistanceStatusEventDTO, error) {
	return s.repo.GetEventsByRequestID(ctx, userID, requestID)
}
