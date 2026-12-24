import { atMidnight, yearOf } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { AgendaArtist, Appointment } from "./agendaQueries.ts";
import { artistLabel } from "./artistForm.ts";

/** How a session stands, in one word. */
const STATUS_LABELS: Readonly<Record<Appointment["status"], () => string>> = {
  requested: () => m.agenda_status_requested(),
  confirmed: () => m.agenda_status_confirmed(),
  completed: () => m.agenda_status_completed(),
  no_show: () => m.agenda_status_no_show(),
  cancelled: () => m.agenda_status_cancelled(),
  declined: () => m.agenda_status_declined(),
  expired: () => m.agenda_status_expired(),
};

/** "4 – 10 de janeiro", with the year when it is not the one it is in the studio. */
function weekTitle(first: string, last: string, today: string): string {
  const isThisYear = [first, last].every((day) => yearOf(day) === yearOf(today));
  return new Intl.DateTimeFormat(getLocale(), {
    day: "numeric",
    month: "long",
    ...(isThisYear ? {} : { year: "numeric" }),
    timeZone: "UTC",
  }).formatRange(atMidnight(first), atMidnight(last));
}

/** Who a session is for: the client's name now, or the one it was booked with. */
function personOf({ client, contact }: Appointment): string {
  return client?.name ?? contact?.name ?? "";
}

/** An artist's name on each row, when there are several and everyone is shown; undefined otherwise. */
function artistNames(artists: readonly AgendaArtist[], isEveryone: boolean): ReadonlyMap<string, string> | undefined {
  return isEveryone && artists.length > 1
    ? new Map(artists.map((artist) => [artist.userId, artistLabel(artist)]))
    : undefined;
}

export { artistNames, personOf, STATUS_LABELS, weekTitle };
