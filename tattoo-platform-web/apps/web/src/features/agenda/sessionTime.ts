import type { CalendarDate } from "@internationalized/date";

import { clockTime } from "@/lib/studioText.ts";
import { formatInStudio, toInstant } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

/** With whom and when a session is, as it is typed in the studio's zone. */
interface TimeDraft {
  /** The artist's user id. */
  artist: string;
  day: CalendarDate | null;
  /** `HH:MM`. */
  time: string;
  /** Minutes, as the select's value. */
  duration: string;
}

type TimeErrors = Partial<Record<keyof TimeDraft, string>>;

/** The instant typed, or undefined while the day or the hour is missing. */
function startOf({ day, time }: Pick<TimeDraft, "day" | "time">, timeZone: string): string | undefined {
  return day === null || time === "" ? undefined : toInstant(day.toString(), time, timeZone);
}

/** What was typed, or why it is not a time. */
function checkTime(
  { day, time, duration }: TimeDraft,
  timeZone: string,
): { errors: TimeErrors } | { errors: TimeErrors; when: { startsAt: string; durationMinutes: number } } {
  if (day === null || time === "") {
    return {
      errors: {
        ...(day === null ? { day: m.agenda_error_day() } : {}),
        ...(time === "" ? { time: m.agenda_error_time() } : {}),
      },
    };
  }
  const startsAt = toInstant(day.toString(), time, timeZone);
  return { errors: {}, when: { startsAt, durationMinutes: Number(duration) } };
}

/** The hour the session will start at, when the clocks skip the one typed; undefined when they do not. */
function jumpNote({ day, time }: TimeDraft, timeZone: string): string | undefined {
  const startsAt = startOf({ day, time }, timeZone);
  if (startsAt === undefined) {
    return undefined;
  }
  // As the native input writes it, whatever the page's language.
  const starts = formatInStudio(startsAt, timeZone, "en-GB", { hour: "2-digit", minute: "2-digit" });
  return starts === time ? undefined : m.session_time_jump({ time: clockTime(startsAt, timeZone) });
}

/** The refusals about a session's artist and time, on their fields. */
const TIME_REFUSALS: Readonly<Record<string, () => TimeErrors>> = {
  slot_taken: () => ({ time: m.session_slot_taken() }),
  invalid_time: () => ({ day: m.session_error_far() }),
  artist_not_found: () => ({ artist: m.agenda_artist_not_found() }),
  invalid_duration: () => ({ duration: m.services_error_duration() }),
};

export type { TimeDraft, TimeErrors };
export { checkTime, jumpNote, startOf, TIME_REFUSALS };
