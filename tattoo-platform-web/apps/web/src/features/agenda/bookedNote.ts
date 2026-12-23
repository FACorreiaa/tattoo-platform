import type { AppointmentSaved, AppointmentWarning } from "./sessionQueries.ts";

/**
 * The session just booked and what the API warned about it, so its page says so once. Kept in memory, not in the
 * address, so a reload says nothing.
 */
const booked: { id?: string; warnings: readonly AppointmentWarning[] } = { warnings: [] };

function rememberBooked({ appointment, warnings }: AppointmentSaved): void {
  booked.id = appointment.id;
  booked.warnings = warnings;
}

/** The warnings of the booking that led to this page; undefined when none did. */
function bookedNoteFor(appointmentId: string): readonly AppointmentWarning[] | undefined {
  return booked.id === appointmentId ? booked.warnings : undefined;
}

function forgetBooked(): void {
  delete booked.id;
}

export { bookedNoteFor, forgetBooked, rememberBooked };
