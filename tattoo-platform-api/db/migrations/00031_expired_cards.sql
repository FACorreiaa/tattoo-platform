-- A request that expired, among what staff send by hand (Phase 2c). No new table.
--
--   * appointment_reminders.kind may be expired: the request ended with no answer, and its client has no
--     email to be told by. Such a row is only ever to_send, done or skipped, and starts_at is the time
--     that was asked for.
--
-- Additive for the image that is still running: it makes no such row, and its queue shows none, because
-- there the session of a card must be confirmed or completed.

-- +goose Up
ALTER TABLE appointment_reminders DROP CONSTRAINT appointment_reminders_kind_check;
ALTER TABLE appointment_reminders ADD CONSTRAINT appointment_reminders_kind_check
    CHECK (kind IN ('h48', 'h24', 'aftercare', 'expired'));

-- +goose Down
-- app_owner sees no row of a FORCE table, so without lifting it the DELETE would find none, and the
-- constraint would refuse what is left (as 00025).
ALTER TABLE appointment_reminders NO FORCE ROW LEVEL SECURITY;
DELETE FROM appointment_reminders WHERE kind = 'expired';
ALTER TABLE appointment_reminders FORCE ROW LEVEL SECURITY;
ALTER TABLE appointment_reminders DROP CONSTRAINT appointment_reminders_kind_check;
ALTER TABLE appointment_reminders ADD CONSTRAINT appointment_reminders_kind_check
    CHECK (kind IN ('h48', 'h24', 'aftercare'));
