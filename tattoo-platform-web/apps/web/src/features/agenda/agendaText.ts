import { formatInStudio } from "@/lib/studioTime.ts";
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

/** The hour in the studio, to be read: "09:00", or "9:00 AM" in English, which writes no zero before it. */
function clockTime(iso: string, timeZone: string): string {
  const locale = getLocale();
  return formatInStudio(iso, timeZone, locale, { hour: locale === "en" ? "numeric" : "2-digit", minute: "2-digit" });
}

function yearOf(day: string): string {
  return day.slice(0, "2027".length);
}

/** Midnight UTC of a calendar day, to be formatted in UTC: no zone can shift it. */
function atMidnight(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

const FULL_DAY = { weekday: "long", day: "numeric", month: "long" } as const;
const SHORT_DAY = { weekday: "short", day: "numeric", month: "short" } as const;

/** "segunda-feira, 4 de janeiro", or "segunda, 4/01" when `isShort`; with the year when it is not the studio's today's. */
function dayTitle(day: string, today: string, isShort = false): string {
  return new Intl.DateTimeFormat(getLocale(), {
    ...(isShort ? SHORT_DAY : FULL_DAY),
    ...(yearOf(day) === yearOf(today) ? {} : { year: "numeric" }),
    timeZone: "UTC",
  }).format(atMidnight(day));
}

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

export { artistNames, clockTime, dayTitle, personOf, STATUS_LABELS, weekTitle };
