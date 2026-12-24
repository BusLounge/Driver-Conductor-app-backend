-- Migration: Special Assistance (Driver & Conductor Bus Scope)
-- Target Database: PostgreSQL (Supabase - DO NOT RUN WITHOUT TEAM REVIEW)
-- Source Audit: Verified against live public schema constraints & indexes (2026-12-22)
--
-- IMPORTANT NOTES BEFORE APPLYING:
-- 1. All 4 core feature tables (`bus_service_pricing`, `bus_owner_pricing_agreements`,
--    `assistance_requests`, `assistance_status_events`) and their core constraints/indexes
--    ALREADY EXIST on live Supabase. Do NOT replay old CREATE TABLE DDL.
-- 2. Driver access is intentionally read-only in Driver-Conductor-app-backend to match
--    existing `assistance_status_events_role_check` (which allows `'conductor'`, not `'driver'`).
-- 3. `lounge_guest_position` is NOT dropped in this script because live CHECK constraints
--    `assistance_requests_bus_shape_check` and `assistance_requests_lounge_shape_check`
--    (plus active Passenger/Lounge writers) still depend on it.

BEGIN;

-- ============================================================================
-- STAGE 1 (Safe Additive Forward Migration for Driver-Conductor-app-backend)
-- ============================================================================

-- Covering partial index tailored for GetBusAssistanceByScheduledTrip:
--   WHERE service_type = 'bus' AND scheduled_trip_id = $1
--     AND booking_id IS NOT NULL AND consent_given_at IS NOT NULL
CREATE INDEX IF NOT EXISTS idx_assistance_requests_bus_confirmed_trip_seat
    ON public.assistance_requests USING btree (scheduled_trip_id, bus_booking_seat_id)
    WHERE (
        (service_type)::text = 'bus'::text
        AND bus_booking_seat_id IS NOT NULL
        AND booking_id IS NOT NULL
        AND consent_given_at IS NOT NULL
    );

-- Ensure supporting lookup indexes exist (no-op if already present on live Supabase)
CREATE INDEX IF NOT EXISTS idx_assistance_requests_trip_status
    ON public.assistance_requests USING btree (scheduled_trip_id, status)
    WHERE ((service_type)::text = 'bus'::text);

CREATE INDEX IF NOT EXISTS idx_assistance_status_events_request_time_id
    ON public.assistance_status_events USING btree (request_id, created_at, id);

-- Ensure active_trips lookup by scheduled_trip_id for AuthorizeStaffForScheduledTrip is indexed
CREATE INDEX IF NOT EXISTS idx_active_trips_scheduled_trip_created_at
    ON public.active_trips USING btree (scheduled_trip_id, created_at DESC);

COMMIT;

-- ============================================================================
-- STAGE 2 (OPTIONAL SHARED DB OWNER ONLY — DO NOT UNCOMMENT UNTIL READY)
-- Derived directly from live `pg_get_constraintdef` to deprecate `lounge_guest_position`
-- ONLY after Passenger App & Lounge App stop writing `lounge_guest_position`
-- and all in-flight lounge drafts/payments are reconciled.
-- ============================================================================
-- Pre-flight check (run manually first; all counts must be 0 or reviewed):
-- SELECT count(*) AS pending_position_lounge_drafts
-- FROM public.assistance_requests
-- WHERE service_type = 'lounge' AND status = 'draft' AND lounge_guest_position IS NOT NULL;
--
-- BEGIN;
--
-- ALTER TABLE public.assistance_requests
--     DROP CONSTRAINT IF EXISTS assistance_requests_bus_shape_check,
--     DROP CONSTRAINT IF EXISTS assistance_requests_lounge_shape_check;
--
-- ALTER TABLE public.assistance_requests
--     ADD CONSTRAINT assistance_requests_bus_shape_check CHECK (
--         ((service_type)::text <> 'bus'::text)
--         OR (
--             scheduled_trip_id IS NOT NULL
--             AND trip_seat_id IS NOT NULL
--             AND price_paid IS NOT NULL
--             AND price_paid >= 0::numeric
--             AND pricing_plan_id IS NOT NULL
--             AND lounge_id IS NULL
--             AND lounge_booking_id IS NULL
--             AND lounge_booking_guest_id IS NULL
--         )
--     ),
--     ADD CONSTRAINT assistance_requests_lounge_shape_check CHECK (
--         ((service_type)::text <> 'lounge'::text)
--         OR (
--             lounge_id IS NOT NULL
--             AND scheduled_trip_id IS NULL
--             AND trip_seat_id IS NULL
--             AND bus_booking_seat_id IS NULL
--             AND price_paid IS NULL
--             AND pricing_plan_id IS NULL
--         )
--     );
--
-- ALTER TABLE public.assistance_requests
--     DROP COLUMN IF EXISTS lounge_guest_position;
--
-- COMMIT;
