package database

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/smarttransit/sms-auth-backend/internal/models"
)

func openAssistanceTestDB(t *testing.T) *sqlx.DB {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("ASSISTANCE_TEST_DSN"))
	if dsn == "" {
		t.Skip("ASSISTANCE_TEST_DSN not set; skipping Docker PostgreSQL integration test")
	}

	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("failed to open test postgres: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("failed to ping test postgres: %v", err)
	}
	return db
}

func setupAssistanceSchema(t *testing.T, db *sqlx.DB, includeLoungeGuestPosition bool) {
	t.Helper()
	ctx := context.Background()

	ddl := `
		DROP TABLE IF EXISTS public.assistance_status_events CASCADE;
		DROP TABLE IF EXISTS public.assistance_requests CASCADE;
		DROP TABLE IF EXISTS public.bus_booking_seats CASCADE;
		DROP TABLE IF EXISTS public.bus_bookings CASCADE;
		DROP TABLE IF EXISTS public.trip_seats CASCADE;
		DROP TABLE IF EXISTS public.active_trips CASCADE;
		DROP TABLE IF EXISTS public.scheduled_trips CASCADE;
		DROP TABLE IF EXISTS public.bus_staff_employment CASCADE;
		DROP TABLE IF EXISTS public.bus_staff CASCADE;

		CREATE TABLE public.bus_staff (
			id uuid PRIMARY KEY,
			user_id uuid NOT NULL,
			staff_type varchar(20) NOT NULL,
			is_verified boolean NOT NULL DEFAULT false,
			verification_status varchar(20) NOT NULL DEFAULT 'pending'
		);

		CREATE TABLE public.bus_staff_employment (
			id uuid PRIMARY KEY,
			staff_id uuid NOT NULL REFERENCES public.bus_staff(id),
			is_current boolean NOT NULL DEFAULT true,
			employment_status varchar(20) NOT NULL DEFAULT 'active'
		);

		CREATE TABLE public.scheduled_trips (
			id uuid PRIMARY KEY,
			assigned_driver_id uuid,
			assigned_conductor_id uuid
		);

		CREATE TABLE public.active_trips (
			id uuid PRIMARY KEY,
			scheduled_trip_id uuid NOT NULL REFERENCES public.scheduled_trips(id),
			driver_id uuid,
			conductor_id uuid,
			created_at timestamptz NOT NULL DEFAULT NOW()
		);

		CREATE TABLE public.trip_seats (
			id uuid PRIMARY KEY,
			scheduled_trip_id uuid NOT NULL REFERENCES public.scheduled_trips(id)
		);

		CREATE TABLE public.bus_bookings (
			id uuid PRIMARY KEY,
			booking_id uuid NOT NULL,
			scheduled_trip_id uuid NOT NULL REFERENCES public.scheduled_trips(id)
		);

		CREATE TABLE public.bus_booking_seats (
			id uuid PRIMARY KEY,
			bus_booking_id uuid NOT NULL REFERENCES public.bus_bookings(id),
			trip_seat_id uuid NOT NULL REFERENCES public.trip_seats(id),
			scheduled_trip_id uuid NOT NULL REFERENCES public.scheduled_trips(id)
		);

		CREATE TABLE public.assistance_requests (
			id uuid PRIMARY KEY,
			user_id uuid NOT NULL,
			booking_id uuid,
			bus_booking_seat_id uuid REFERENCES public.bus_booking_seats(id),
			trip_seat_id uuid REFERENCES public.trip_seats(id),
			scheduled_trip_id uuid REFERENCES public.scheduled_trips(id),
			lounge_booking_id uuid,
			service_type varchar(20) NOT NULL CHECK (service_type IN ('bus', 'lounge')),
			assistance_type varchar(30) NOT NULL CHECK (assistance_type IN ('walking', 'wheelchair', 'boarding', 'vision', 'hearing', 'other')),
			notes text,
			pricing_plan_id uuid,
			price_paid numeric NOT NULL DEFAULT 0,
			status varchar(30) NOT NULL CHECK (status IN ('draft', 'requested', 'acknowledged', 'in_progress', 'completed', 'cancelled', 'expired', 'unable_to_assist')),
			assigned_staff_id uuid,
			consent_given_at timestamptz,
			scheduled_at timestamptz,
			completed_at timestamptz,
			expires_at timestamptz,
			cancelled_at timestamptz,
			cancel_reason text,
			created_at timestamptz NOT NULL DEFAULT NOW(),
			updated_at timestamptz NOT NULL DEFAULT NOW()
		);

		CREATE TABLE public.assistance_status_events (
			id bigserial PRIMARY KEY,
			request_id uuid NOT NULL REFERENCES public.assistance_requests(id) ON DELETE CASCADE,
			previous_status varchar(30),
			new_status varchar(30) NOT NULL,
			updated_by uuid,
			updated_by_role varchar(30) NOT NULL CHECK (updated_by_role IN ('system','passenger','conductor','lounge_owner','lounge_staff','bus_owner')),
			notes text,
			created_at timestamptz NOT NULL DEFAULT NOW()
		);
	`
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatalf("failed to create test schema: %v", err)
	}

	if includeLoungeGuestPosition {
		if _, err := db.ExecContext(ctx, `ALTER TABLE public.assistance_requests ADD COLUMN lounge_guest_position integer`); err != nil {
			t.Fatalf("failed to add lounge_guest_position: %v", err)
		}
	}
}

type assistanceFixtures struct {
	driverUserID      string
	conductorUserID   string
	replacedUserID    string
	driverStaffID     string
	conductorStaffID  string
	replacedStaffID   string
	tripID            string
	seatID            string
	seatOtherID       string
	busReqID          string
	draftReqID        string
	loungeReqID       string
}

func seedAssistanceFixtures(t *testing.T, db *sqlx.DB) assistanceFixtures {
	t.Helper()
	ctx := context.Background()

	f := assistanceFixtures{
		driverUserID:     "11111111-1111-1111-1111-111111111111",
		conductorUserID:  "22222222-2222-2222-2222-222222222222",
		replacedUserID:   "33333333-3333-3333-3333-333333333333",
		driverStaffID:    "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		conductorStaffID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
		replacedStaffID:  "cccccccc-cccc-cccc-cccc-cccccccccccc",
		tripID:           "dddddddd-dddd-dddd-dddd-dddddddddddd",
		seatID:           "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee",
		seatOtherID:      "ffffffff-ffff-ffff-ffff-ffffffffffff",
		busReqID:         "10101010-1010-1010-1010-101010101010",
		draftReqID:       "20202020-2020-2020-2020-202020202020",
		loungeReqID:      "30303030-3030-3030-3030-303030303030",
	}

	bookingMasterID := "40404040-4040-4040-4040-404040404040"
	busBookingID := "50505050-5050-5050-5050-505050505050"
	tripSeatID := "60606060-6060-6060-6060-606060606060"
	tripSeatOtherID := "70707070-7070-7070-7070-707070707070"
	activeTripID := "80808080-8080-8080-8080-808080808080"
	passengerID := "90909090-9090-9090-9090-909090909090"

	statements := []struct {
		query string
		args  []interface{}
	}{
		{
			`INSERT INTO public.bus_staff (id, user_id, staff_type, is_verified, verification_status) VALUES
				($1, $4, 'driver', true, 'approved'),
				($2, $5, 'conductor', true, 'approved'),
				($3, $6, 'conductor', true, 'approved')`,
			[]interface{}{f.driverStaffID, f.conductorStaffID, f.replacedStaffID, f.driverUserID, f.conductorUserID, f.replacedUserID},
		},
		{
			`INSERT INTO public.bus_staff_employment (id, staff_id, is_current, employment_status) VALUES
				('e1111111-1111-1111-1111-111111111111', $1, true, 'active'),
				('e2222222-2222-2222-2222-222222222222', $2, true, 'active'),
				('e3333333-3333-3333-3333-333333333333', $3, true, 'active')`,
			[]interface{}{f.driverStaffID, f.conductorStaffID, f.replacedStaffID},
		},
		{
			`INSERT INTO public.scheduled_trips (id, assigned_driver_id, assigned_conductor_id) VALUES ($1, $2, $3)`,
			[]interface{}{f.tripID, f.driverStaffID, f.replacedStaffID},
		},
		{
			`INSERT INTO public.active_trips (id, scheduled_trip_id, driver_id, conductor_id) VALUES ($1, $2, $3, $4)`,
			[]interface{}{activeTripID, f.tripID, f.driverStaffID, f.conductorStaffID},
		},
		{
			`INSERT INTO public.trip_seats (id, scheduled_trip_id) VALUES ($1, $3), ($2, $3)`,
			[]interface{}{tripSeatID, tripSeatOtherID, f.tripID},
		},
		{
			`INSERT INTO public.bus_bookings (id, booking_id, scheduled_trip_id) VALUES ($1, $2, $3)`,
			[]interface{}{busBookingID, bookingMasterID, f.tripID},
		},
		{
			`INSERT INTO public.bus_booking_seats (id, bus_booking_id, trip_seat_id, scheduled_trip_id) VALUES
				($1, $3, $4, $6),
				($2, $3, $5, $6)`,
			[]interface{}{f.seatID, f.seatOtherID, busBookingID, tripSeatID, tripSeatOtherID, f.tripID},
		},
		{
			`INSERT INTO public.assistance_requests (
				id, user_id, booking_id, bus_booking_seat_id, trip_seat_id, scheduled_trip_id,
				service_type, assistance_type, notes, status, consent_given_at
			) VALUES ($1, $2, $3, $4, $5, $6, 'bus', 'wheelchair', 'Needs ramp boarding', 'requested', NOW())`,
			[]interface{}{f.busReqID, passengerID, bookingMasterID, f.seatID, tripSeatID, f.tripID},
		},
		{
			`INSERT INTO public.assistance_requests (
				id, user_id, booking_id, bus_booking_seat_id, trip_seat_id, scheduled_trip_id,
				service_type, assistance_type, status, consent_given_at
			) VALUES ($1, $2, $3, $4, $5, $6, 'bus', 'walking', 'draft', NOW())`,
			[]interface{}{f.draftReqID, passengerID, bookingMasterID, f.seatOtherID, tripSeatOtherID, f.tripID},
		},
		{
			`INSERT INTO public.assistance_requests (
				id, user_id, booking_id, scheduled_trip_id,
				service_type, assistance_type, status, consent_given_at
			) VALUES ($1, $2, $3, $4, 'lounge', 'boarding', 'requested', NOW())`,
			[]interface{}{f.loungeReqID, passengerID, bookingMasterID, f.tripID},
		},
	}

	for _, stmt := range statements {
		if _, err := db.ExecContext(ctx, stmt.query, stmt.args...); err != nil {
			t.Fatalf("failed to seed fixtures (%s): %v", stmt.query, err)
		}
	}
	return f
}

func TestAssistanceRepository_IntegrationSchemasAndConcurrency(t *testing.T) {
	db := openAssistanceTestDB(t)
	ctx := context.Background()

	for _, tc := range []struct {
		name                       string
		includeLoungeGuestPosition bool
	}{
		{name: "live_23_column_schema", includeLoungeGuestPosition: true},
		{name: "proposed_22_column_schema", includeLoungeGuestPosition: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupAssistanceSchema(t, db, tc.includeLoungeGuestPosition)
			f := seedAssistanceFixtures(t, db)
			repo := NewAssistanceRepository(db)

			// Replaced scheduled conductor must be forbidden when active_trips assigns another conductor
			if _, err := repo.AuthorizeStaffForScheduledTrip(ctx, f.replacedUserID, f.tripID); !errors.Is(err, ErrAssistanceForbidden) {
				t.Fatalf("expected ErrAssistanceForbidden for replaced conductor, got %v", err)
			}

			// Driver gets read-only access (allowed_actions is empty)
			driverList, err := repo.GetBusAssistanceByScheduledTrip(ctx, f.tripID, models.StaffTypeDriver)
			if err != nil {
				t.Fatalf("driver list failed: %v", err)
			}
			if len(driverList) != 1 || driverList[0].ID != f.busReqID {
				t.Fatalf("expected exactly 1 visible bus request, got %+v", driverList)
			}
			if len(driverList[0].AllowedActions) != 0 {
				t.Fatalf("expected empty allowed_actions for driver, got %v", driverList[0].AllowedActions)
			}

			// Driver mutation is rejected cleanly with ErrAssistanceForbidden (never violates role check)
			if _, err := repo.UpdateStatusAtomic(ctx, f.driverUserID, f.busReqID, models.UpdateAssistanceStatusRequest{
				ExpectedStatus: models.AssistanceStatusRequested,
				NewStatus:      models.AssistanceStatusAcknowledged,
			}); !errors.Is(err, ErrAssistanceForbidden) {
				t.Fatalf("expected ErrAssistanceForbidden for driver mutation, got %v", err)
			}

			// Conductor sees valid next actions
			condList, err := repo.GetBusAssistanceByScheduledTrip(ctx, f.tripID, models.StaffTypeConductor)
			if err != nil {
				t.Fatalf("conductor list failed: %v", err)
			}
			if len(condList[0].AllowedActions) != 2 {
				t.Fatalf("expected 2 conductor actions, got %v", condList[0].AllowedActions)
			}

			// Concurrent acknowledgement race: exactly one succeeds, one returns 409 conflict
			var wg sync.WaitGroup
			errs := make([]error, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					_, errs[idx] = repo.UpdateStatusAtomic(ctx, f.conductorUserID, f.busReqID, models.UpdateAssistanceStatusRequest{
						ExpectedStatus: models.AssistanceStatusRequested,
						NewStatus:      models.AssistanceStatusAcknowledged,
					})
				}(i)
			}
			wg.Wait()

			successCount := 0
			conflictCount := 0
			for _, e := range errs {
				if e == nil {
					successCount++
				} else if errors.Is(e, ErrAssistanceConflict) {
					conflictCount++
				} else {
					t.Fatalf("unexpected concurrent error: %v", e)
				}
			}
			if successCount != 1 || conflictCount != 1 {
				t.Fatalf("expected 1 success and 1 conflict, got success=%d conflict=%d errs=%v", successCount, conflictCount, errs)
			}

			// Advance acknowledged -> in_progress -> completed
			if _, err := repo.UpdateStatusAtomic(ctx, f.conductorUserID, f.busReqID, models.UpdateAssistanceStatusRequest{
				ExpectedStatus: models.AssistanceStatusAcknowledged,
				NewStatus:      models.AssistanceStatusInProgress,
			}); err != nil {
				t.Fatalf("expected in_progress transition to succeed: %v", err)
			}
			completed, err := repo.UpdateStatusAtomic(ctx, f.conductorUserID, f.busReqID, models.UpdateAssistanceStatusRequest{
				ExpectedStatus: models.AssistanceStatusInProgress,
				NewStatus:      models.AssistanceStatusCompleted,
			})
			if err != nil {
				t.Fatalf("expected completed transition to succeed: %v", err)
			}
			if completed.CompletedAt == nil {
				t.Fatalf("expected completed_at timestamp to be populated")
			}

			// Events timeline contains 3 atomic conductor audit rows
			events, err := repo.GetEventsByRequestID(ctx, f.conductorUserID, f.busReqID)
			if err != nil {
				t.Fatalf("failed to fetch events: %v", err)
			}
			if len(events) != 3 {
				t.Fatalf("expected 3 events, got %d", len(events))
			}

			// Hidden draft & lounge requests must return ErrAssistanceNotFound
			if _, err := repo.GetEventsByRequestID(ctx, f.conductorUserID, f.draftReqID); !errors.Is(err, ErrAssistanceNotFound) {
				t.Fatalf("expected draft request events to return ErrAssistanceNotFound, got %v", err)
			}
			if _, err := repo.GetEventsByRequestID(ctx, f.conductorUserID, f.loungeReqID); !errors.Is(err, ErrAssistanceNotFound) {
				t.Fatalf("expected lounge request events to return ErrAssistanceNotFound, got %v", err)
			}

			// unable_to_assist without reason fails validation cleanly and leaves DB untouched
			_, err = db.ExecContext(ctx, `UPDATE public.assistance_requests SET status = 'requested', updated_at = NOW() WHERE id = $1`, f.busReqID)
			if err != nil {
				t.Fatalf("reset status failed: %v", err)
			}
			if _, err := repo.UpdateStatusAtomic(ctx, f.conductorUserID, f.busReqID, models.UpdateAssistanceStatusRequest{
				ExpectedStatus: models.AssistanceStatusRequested,
				NewStatus:      models.AssistanceStatusUnableToAssist,
			}); !errors.Is(err, ErrAssistanceValidation) {
				t.Fatalf("expected ErrAssistanceValidation for missing unable_to_assist reason, got %v", err)
			}

			reason := "  Step lift malfunctioning on assigned coach  "
			unableDTO, err := repo.UpdateStatusAtomic(ctx, f.conductorUserID, f.busReqID, models.UpdateAssistanceStatusRequest{
				ExpectedStatus: models.AssistanceStatusRequested,
				NewStatus:      models.AssistanceStatusUnableToAssist,
				Notes:          &reason,
			})
			if err != nil {
				t.Fatalf("expected unable_to_assist with reason to succeed, got %v", err)
			}
			if unableDTO.Status != models.AssistanceStatusUnableToAssist || len(unableDTO.AllowedActions) != 0 {
				t.Fatalf("unexpected unable_to_assist result: %+v", unableDTO)
			}
		})
	}
}
