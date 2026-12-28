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

/** What each row says of its artist, by their id; undefined where one artist's agenda is shown. */
type ArtistNames = ReadonlyMap<string, string | undefined> | undefined;

/** The artists' names when everyone is shown. A studio's one artist goes without saying. */
function artistNames(artists: readonly AgendaArtist[], isEveryone: boolean): ArtistNames {
  if (!isEveryone || artists.length === 0) {
    return undefined;
  }
  return new Map(artists.map((artist) => [artist.userId, artists.length > 1 ? artistLabel(artist) : undefined]));
}

/** What a row says of its artist, who may have left: a guest does, and their sessions stay. */
function nameOn(names: ArtistNames, artistId: string): string | undefined {
  return names === undefined || names.has(artistId) ? names?.get(artistId) : m.agenda_artist_gone();
}

export type { ArtistNames };
export { artistNames, nameOn, personOf, STATUS_LABELS, weekTitle };
