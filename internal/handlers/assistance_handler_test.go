package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/smarttransit/sms-auth-backend/internal/middleware"
	"github.com/smarttransit/sms-auth-backend/internal/models"
)

func TestAssistanceHandler_ValidationAndAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewAssistanceHandler(nil, logrus.New())

	t.Run("rejects unauthenticated trip list request", func(t *testing.T) {
		r := gin.New()
		r.GET("/api/v1/scheduled-trips/:id/assistance-requests", handler.GetTripAssistanceRequests)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-trips/11111111-1111-1111-1111-111111111111/assistance-requests", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", w.Code)
		}
	})

	t.Run("rejects invalid scheduled trip uuid", func(t *testing.T) {
		r := gin.New()
		r.GET("/api/v1/scheduled-trips/:id/assistance-requests", func(c *gin.Context) {
			c.Set(middleware.UserContextKey, middleware.UserContext{UserID: uuid.New()})
			handler.GetTripAssistanceRequests(c)
		})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-trips/not-a-uuid/assistance-requests", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})

	t.Run("rejects status update missing required new_status", func(t *testing.T) {
		r := gin.New()
		r.PATCH("/api/v1/assistance-requests/:id/status", func(c *gin.Context) {
			c.Set(middleware.UserContextKey, middleware.UserContext{UserID: uuid.New()})
			handler.UpdateAssistanceStatus(c)
		})

		body, _ := json.Marshal(map[string]string{"expected_status": "requested"})
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/assistance-requests/11111111-1111-1111-1111-111111111111/status", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d", w.Code)
		}
	})

	t.Run("rejects invalid assistance request uuid for events", func(t *testing.T) {
		r := gin.New()
		r.GET("/api/v1/assistance-requests/:id/events", func(c *gin.Context) {
			c.Set(middleware.UserContextKey, middleware.UserContext{UserID: uuid.New()})
			handler.GetAssistanceEvents(c)
		})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/assistance-requests/bad-id/events", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})
}

func TestAllowedBusAssistanceActions(t *testing.T) {
	if got := models.AllowedBusAssistanceActions(models.StaffTypeDriver, models.AssistanceStatusRequested); len(got) != 0 {
		t.Fatalf("expected driver to have read-only empty actions, got %v", got)
	}
	if !models.IsValidBusAssistanceTransition(models.AssistanceStatusRequested, models.AssistanceStatusAcknowledged) {
		t.Fatalf("expected requested -> acknowledged to be valid")
	}
	if models.IsValidBusAssistanceTransition(models.AssistanceStatusRequested, models.AssistanceStatusCompleted) {
		t.Fatalf("expected requested -> completed shortcut to be invalid")
	}
}
