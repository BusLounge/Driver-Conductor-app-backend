package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/smarttransit/sms-auth-backend/internal/database"
	"github.com/smarttransit/sms-auth-backend/internal/middleware"
	"github.com/smarttransit/sms-auth-backend/internal/models"
	"github.com/smarttransit/sms-auth-backend/internal/services"
)

// AssistanceHandler exposes bus assistance endpoints for assigned drivers and conductors.
type AssistanceHandler struct {
	service *services.AssistanceService
	logger  *logrus.Logger
}

// NewAssistanceHandler creates a new AssistanceHandler.
func NewAssistanceHandler(service *services.AssistanceService, logger *logrus.Logger) *AssistanceHandler {
	return &AssistanceHandler{
		service: service,
		logger:  logger,
	}
}

// GetTripAssistanceRequests handles GET /api/v1/scheduled-trips/:id/assistance-requests.
func (h *AssistanceHandler) GetTripAssistanceRequests(c *gin.Context) {
	userCtx, exists := middleware.GetUserContext(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized", "message": "Authentication required"})
		return
	}

	tripID := c.Param("id")
	if _, err := uuid.Parse(tripID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_trip_id", "message": "Invalid scheduled trip ID"})
		return
	}

	requests, err := h.service.ListForScheduledTrip(c.Request.Context(), userCtx.UserID.String(), tripID)
	if err != nil {
		h.writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"scheduled_trip_id":   tripID,
		"assistance_requests": requests,
		"count":               len(requests),
	})
}

// UpdateAssistanceStatus handles PATCH /api/v1/assistance-requests/:id/status.
func (h *AssistanceHandler) UpdateAssistanceStatus(c *gin.Context) {
	userCtx, exists := middleware.GetUserContext(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized", "message": "Authentication required"})
		return
	}

	requestID := c.Param("id")
	if _, err := uuid.Parse(requestID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request_id", "message": "Invalid assistance request ID"})
		return
	}

	var req models.UpdateAssistanceStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation_error", "message": "Invalid request payload"})
		return
	}

	updated, err := h.service.UpdateStatus(c.Request.Context(), userCtx.UserID.String(), requestID, req)
	if err != nil {
		h.writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"assistance_request": updated,
	})
}

// GetAssistanceEvents handles GET /api/v1/assistance-requests/:id/events.
func (h *AssistanceHandler) GetAssistanceEvents(c *gin.Context) {
	userCtx, exists := middleware.GetUserContext(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized", "message": "Authentication required"})
		return
	}

	requestID := c.Param("id")
	if _, err := uuid.Parse(requestID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request_id", "message": "Invalid assistance request ID"})
		return
	}

	events, err := h.service.ListEvents(c.Request.Context(), userCtx.UserID.String(), requestID)
	if err != nil {
		h.writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"request_id": requestID,
		"events":     events,
		"count":      len(events),
	})
}

func (h *AssistanceHandler) writeError(c *gin.Context, err error) {
	var conflictErr *database.AssistanceConflictError
	switch {
	case errors.As(err, &conflictErr):
		c.JSON(http.StatusConflict, gin.H{
			"error":              "status_conflict",
			"message":            conflictErr.Message,
			"assistance_request": conflictErr.Current,
		})
	case errors.Is(err, database.ErrAssistanceForbidden):
		c.JSON(http.StatusForbidden, gin.H{
			"error":   "forbidden",
			"message": "You are not authorized for this assistance request",
		})
	case errors.Is(err, database.ErrAssistanceNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "not_found",
			"message": "Assistance request not found",
		})
	case errors.Is(err, database.ErrInvalidAssistanceTransition), errors.Is(err, database.ErrAssistanceValidation):
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":   "validation_error",
			"message": err.Error(),
		})
	default:
		if h.logger != nil {
			h.logger.WithError(err).Error("Assistance request operation failed")
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "Failed to process assistance request",
		})
	}
}
