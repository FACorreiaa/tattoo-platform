import { m } from "@/paraglide/messages.js";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { newsByHand } from "./clientNews.ts";
import { whenText } from "./sessionText.ts";
import type { Note } from "./useSaid.ts";

/** What the studio's days are told by. */
type Zone = Pick<AgendaDays, "timeZone" | "today">;

interface Confirmed {
  /** As the API has it: it may have been moved elsewhere since the page read it. */
  appointment: Appointment;
  /** Left out for a guest who cannot open their record. */
  client?: Note["client"];
}

/** What to say once a request is confirmed: for when, whose client record it is on, and what is left to tell them. */
function confirmedNote({ appointment, client }: Confirmed, { timeZone, today }: Zone): Note {
  return {
    text: m.request_confirmed({ name: personOf(appointment), when: whenText(appointment, timeZone, today) }),
    client,
    news: newsByHand(appointment, "confirmed"),
  };
}

function declinedNote(appointment: Appointment): Note {
  return {
    text: m.request_declined({ name: personOf(appointment) }),
    news: newsByHand(appointment, "declined"),
  };
}

export type { Zone };
export { confirmedNote, declinedNote };
