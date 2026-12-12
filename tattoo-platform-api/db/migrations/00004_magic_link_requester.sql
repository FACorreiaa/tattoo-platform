-- Where a sign-in link was asked for, so the per-hour limit counts each requester on
-- its own (identity.prepareLink). Without it, anyone who knew an owner's address could
-- spend the owner's whole allowance and lock them out.
--
-- requested_from is clientip.Bucket of the caller: an IPv4 address, or an IPv6 /64.
-- It is personal data, kept as long as the magic_links row. Nothing deletes old rows
-- yet: a retention job is owed before the pilot. It must keep used links for a year,
-- which the account-cap exemption reads (CountRecentMagicLinks).
--
-- Nullable, so the image already running (which does not write it) keeps working while
-- this migration runs before it is replaced.

-- +goose Up
ALTER TABLE magic_links ADD COLUMN requested_from inet;

-- +goose Down
ALTER TABLE magic_links DROP COLUMN requested_from;
