-- Queries for guest spots and the studio's guest access window. guest_spots is a tenant
-- table: call these inside rls.WithTenant. users, memberships and tenants are global, so
-- the queries on them name the user or tenant explicitly; WithTenant does not filter them.

-- name: GetTenantGuestSettings :one
-- The studio's name, email locale and access window.
SELECT name, default_locale, guest_access_days_before, guest_access_days_after, time_zone
FROM tenants
WHERE id = @tenant_id;

-- name: UpdateTenantGuestSettings :one
UPDATE tenants
SET guest_access_days_before = @days_before,
    guest_access_days_after  = @days_after,
    time_zone                = @time_zone
WHERE id = @tenant_id
RETURNING guest_access_days_before, guest_access_days_after, time_zone;

-- name: TimeZoneKnown :one
-- Whether Postgres knows the zone. A name Go accepts but Postgres does not would make
-- GuestAccessActive fail for every guest of the studio.
SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_timezone_names WHERE name = @name::text)::bool AS known;

-- name: EnsureUserByEmail :one
-- The user with this (normalised) email, created if new. Unlike UpsertUserByEmail it
-- leaves an existing user's locale alone. The no-op update makes RETURNING see the row
-- on conflict too.
INSERT INTO users (email)
VALUES (@email)
ON CONFLICT (email) DO UPDATE
SET email = EXCLUDED.email
RETURNING id;

-- name: GetMembershipRole :one
SELECT role
FROM memberships
WHERE user_id = @user_id AND tenant_id = @tenant_id;

-- name: CreateGuestSpot :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO guest_spots (tenant_id, user_id, guest_name, starts_on, ends_on, announce)
VALUES (@tenant_id, @user_id, @guest_name, @starts_on, @ends_on, @announce)
RETURNING *;

-- name: SeedGuestSpot :one
-- For the demo seed only: a spot created already in the given status, since accepting
-- an invitation is the guest's own act and the seed has no signed-in guest.
INSERT INTO guest_spots (tenant_id, user_id, guest_name, starts_on, ends_on, announce, status)
VALUES (@tenant_id, @user_id, @guest_name, @starts_on, @ends_on, @announce, @status)
RETURNING id;

-- name: ListGuestSpots :many
-- Every spot the scope may see: all of the studio's for staff, a guest's own for a guest.
SELECT s.id, s.user_id, s.guest_name, u.email, s.starts_on, s.ends_on, s.status, s.announce, s.cancelled_at
FROM guest_spots s
JOIN users u ON u.id = s.user_id
ORDER BY s.starts_on, s.id;

-- name: GetGuestSpot :one
SELECT s.id, s.user_id, s.guest_name, u.email, s.starts_on, s.ends_on, s.status, s.announce, s.cancelled_at
FROM guest_spots s
JOIN users u ON u.id = s.user_id
WHERE s.id = @id;

-- name: AcceptGuestSpot :execrows
-- Only the guest the spot is for, and only from invited. Zero rows: not found, not
-- theirs, or not invited; the caller reads the spot to tell which.
UPDATE guest_spots
SET status = 'confirmed'
WHERE id = @id AND user_id = app_current_user_id() AND status = 'invited';

-- name: CancelGuestSpot :execrows
-- Zero rows: not found, or already cancelled.
UPDATE guest_spots
SET status = 'cancelled', cancelled_at = now()
WHERE id = @id AND status <> 'cancelled';

-- name: GuestAccessActive :one
-- Whether one of the signed-in guest's confirmed spots grants access at @now. The window
-- opens at 00:00 (studio time) guest_access_days_before days before starts_on and closes
-- at 00:00 guest_access_days_after + 1 days after ends_on. It reads only the guest's own
-- spots, which guest_inactive may see, so authentication can run it before it knows
-- whether the guest is active. guestwindow.Window.AccessAt is the same rule in Go; the
-- tests hold both to one set of vectors.
SELECT EXISTS (
    SELECT 1
    FROM guest_spots s
    JOIN tenants t ON t.id = s.tenant_id
    WHERE s.user_id = app_current_user_id()
      AND s.status = 'confirmed'
      AND @now::timestamptz >= ((s.starts_on - t.guest_access_days_before)::timestamp AT TIME ZONE t.time_zone)
      AND @now::timestamptz < ((s.ends_on + 1 + t.guest_access_days_after)::timestamp AT TIME ZONE t.time_zone)
)::bool AS active;

-- name: ListOwnGuestSpots :many
-- The signed-in guest's own spots at the scope's studio, for /me. Run it under the
-- guest's guest_inactive scope, whose policy shows only their own rows; the user_id
-- filter says the same for any other scope.
SELECT id, starts_on, ends_on, status
FROM guest_spots
WHERE user_id = app_current_user_id()
ORDER BY starts_on, id;

-- name: ListAgendaGuests :many
-- The guests who have an agenda at the studio, with the name of their first such spot: invited or
-- confirmed, and the access a spot gives not closed at now (GuestAccessActive's upper bound).
SELECT DISTINCT ON (s.user_id) s.user_id, s.guest_name
FROM guest_spots s
JOIN tenants t ON t.id = s.tenant_id
WHERE s.status IN ('invited', 'confirmed')
  AND sqlc.arg(now)::timestamptz < ((s.ends_on + 1 + t.guest_access_days_after)::timestamp AT TIME ZONE t.time_zone)
ORDER BY s.user_id, s.starts_on, s.id;

-- name: ListPublicGuestDays :many
-- The days a visitor may ask for a guest: those of their confirmed and announced spots that are not
-- over on the studio's calendar at now, as ListAnnouncedGuestSpots, without its limit of six.
SELECT s.user_id, s.guest_name, s.starts_on, s.ends_on
FROM guest_spots s
JOIN tenants t ON t.id = s.tenant_id
WHERE s.status = 'confirmed'
  AND s.announce
  AND s.ends_on >= (sqlc.arg(now)::timestamptz AT TIME ZONE t.time_zone)::date
ORDER BY s.user_id, s.starts_on, s.id;
