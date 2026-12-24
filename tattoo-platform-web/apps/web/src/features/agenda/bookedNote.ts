import type { BookContext, BookDraft } from "./bookDraft.ts";
import { canChooseTold } from "./bookingReach.ts";
import type { News } from "./clientNews.ts";
import { newsByHand } from "./clientNews.ts";
import type { AppointmentSaved, AppointmentWarning } from "./sessionQueries.ts";

/** What the booking of a session leaves to say on its page. */
interface Booked {
  warnings: readonly AppointmentWarning[];
  /** What the client still has to be told by hand. */
  news?: News | undefined;
}

/**
 * The session just booked and what there is to say about it, so its page says so once. Kept in memory, not in the
 * address, so a reload says nothing.
 */
const last: { id?: string; booked: Booked } = { booked: { warnings: [] } };

/** `draft` is what was booked: whoever staff chose not to tell is not told by hand either. */
function rememberBooked(
  { appointment, warnings }: AppointmentSaved,
  draft: BookDraft,
  context: Pick<BookContext, "lead" | "timeZone">,
): void {
  const isTold = draft.isTold || !canChooseTold(draft, context);
  last.id = appointment.id;
  last.booked = { warnings, news: isTold ? newsByHand(appointment, "confirmed") : undefined };
}

/** What the booking that led to this page left to say; undefined when none did. */
function bookedNoteFor(appointmentId: string): Booked | undefined {
  return last.id === appointmentId ? last.booked : undefined;
}

function forgetBooked(): void {
  delete last.id;
}

export type { Booked };
export { bookedNoteFor, forgetBooked, rememberBooked };
