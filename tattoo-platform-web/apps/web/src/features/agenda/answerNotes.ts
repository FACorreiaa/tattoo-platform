import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { newsByHand } from "./clientNews.ts";
import type { BookingConfirmed } from "./requestQueries.ts";
import type { Note } from "./useSaid.ts";

/** What to say once a request is confirmed: whose client record it is on, and what is left to tell them. */
function confirmedNote({ appointment, client }: BookingConfirmed): Note {
  return {
    text: m.request_confirmed({ name: personOf(appointment) }),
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

export { confirmedNote, declinedNote };
