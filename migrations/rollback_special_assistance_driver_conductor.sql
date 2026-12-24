-- Rollback: Special Assistance (Driver & Conductor Bus Scope)
-- Companion To: migrations/migrate_special_assistance_driver_conductor.sql
-- Target Database: PostgreSQL (Supabase - DO NOT RUN WITHOUT TEAM REVIEW)
--
-- IMPORTANT SAFETY NOTES:
-- 1. This rollback ONLY removes objects newly added by
--    `migrate_special_assistance_driver_conductor.sql`.
-- 2. It intentionally preserves all tables, rows, audit history, and pre-existing
--    Supabase indexes (`idx_assistance_requests_trip_status`,
--    `idx_assistance_status_events_request_time_id`).

BEGIN;

-- ============================================================================
-- STAGE 1 ROLLBACK (Reverses Stage 1 additive indexes only)
-- ============================================================================

DROP INDEX IF EXISTS public.idx_assistance_requests_bus_confirmed_trip_seat;
DROP INDEX IF EXISTS public.idx_active_trips_scheduled_trip_created_at;

COMMIT;

-- ============================================================================
-- STAGE 2 ROLLBACK (ONLY USE IF COMMENTED STAGE 2 WAS PREVIOUSLY EXECUTED)
-- Restores `lounge_guest_position` and exact original shape CHECK constraints
-- (`pg_get_constraintdef` baseline from 2026-12-22).
--
-- WARNING: Before re-adding `lounge_guest_position >= 1` on `service_type = 'lounge'`,
-- backfill `lounge_guest_position` on any newly created lounge rows from their
-- frozen `booking_intent_legs.leg_intent` guest array (or pre-migration backup).
-- Verify zero NULL lounge positions remain first:
--   SELECT count(*) FROM public.assistance_requests
--   WHERE service_type = 'lounge' AND lounge_guest_position IS NULL;
-- ============================================================================
-- BEGIN;
--
-- ALTER TABLE public.assistance_requests
--     ADD COLUMN IF NOT EXISTS lounge_guest_position smallint;
--
-- -- Backfill `lounge_guest_position` from backup/intent here before re-applying CHECK constraints
-- -- if any `'lounge'` rows were inserted after Stage 2 ran.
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
--             AND price_paid >= (0)::numeric
--             AND pricing_plan_id IS NOT NULL
--             AND lounge_id IS NULL
--             AND lounge_guest_position IS NULL
--             AND lounge_booking_id IS NULL
--             AND lounge_booking_guest_id IS NULL
--         )
--     ),
--     ADD CONSTRAINT assistance_requests_lounge_shape_check CHECK (
--         ((service_type)::text <> 'lounge'::text)
--         OR (
--             lounge_id IS NOT NULL
--             AND lounge_guest_position IS NOT NULL
--             AND lounge_guest_position >= 1
--             AND scheduled_trip_id IS NULL
--             AND trip_seat_id IS NULL
--             AND bus_booking_seat_id IS NULL
--             AND price_paid IS NULL
--             AND pricing_plan_id IS NULL
--         )
--     );
--
-- COMMIT;
