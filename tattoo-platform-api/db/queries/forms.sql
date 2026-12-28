-- Queries of the form before a session (00029_appointment_forms.sql). A tenant table: call these
-- inside rls.WithTenant.

-- name: PutAppointmentForm :one
-- What the client sent, in the place of what they had sent before. Take LockArtistAgenda and then
-- the session first (agenda.Service.change): the row holds its session through the foreign key.
INSERT INTO appointment_forms (
    tenant_id, appointment_id, adult, policy_version, idea, budget_cents, view, zone, side, width_cm, design_notes, submitted_at
) VALUES (
    @tenant_id, @appointment_id, true, @policy_version, @idea, @budget_cents, @view, @zone, @side, @width_cm, @design_notes, @submitted_at
)
ON CONFLICT (tenant_id, appointment_id) DO UPDATE
SET policy_version = EXCLUDED.policy_version, idea = EXCLUDED.idea, budget_cents = EXCLUDED.budget_cents,
    view = EXCLUDED.view, zone = EXCLUDED.zone, side = EXCLUDED.side, width_cm = EXCLUDED.width_cm,
    design_notes = EXCLUDED.design_notes, submitted_at = EXCLUDED.submitted_at
RETURNING *;

-- name: GetAppointmentForm :one
-- No row (pgx.ErrNoRows): the client has not sent it.
SELECT * FROM appointment_forms WHERE appointment_id = @appointment_id;

-- name: GetLeadDetails :one
-- What a session's lead says of the tattoo, for its form to start with.
SELECT idea, budget_max_cents, view, zone, side, width_cm FROM intakes WHERE id = @id;
