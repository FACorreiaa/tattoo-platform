import { parseDate } from "@internationalized/date";

import { dayInStudio, formatInStudio } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

import type { Agenda, Appointment } from "./agendaQueries.ts";
import type { AppointmentMove, AppointmentSaved } from "./sessionQueries.ts";
import { moveSession } from "./sessionQueries.ts";
import type { TimeDraft, TimeErrors } from "./sessionTime.ts";
import { checkTime, TIME_REFUSALS } from "./sessionTime.ts";
import type { DraftForm } from "./useDraftForm.ts";
import { useDraftForm } from "./useDraftForm.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import { failureText } from "./useSessionDesk.ts";

const MINUTE_MS = 60_000;

interface Moving {
  session: Appointment;
  agenda: Agenda;
  desk: SessionDesk;
}

/** The session's time as the fields write it. */
function draftOf({ artistId, startsAt, endsAt }: Appointment, timeZone: string): TimeDraft {
  return {
    artist: artistId,
    day: parseDate(dayInStudio(startsAt, timeZone)),
    time: formatInStudio(startsAt, timeZone, "en-GB", { hour: "2-digit", minute: "2-digit" }),
    duration: String((Date.parse(endsAt) - Date.parse(startsAt)) / MINUTE_MS),
  };
}

/** The same day and hour as `other` says. The night the clocks go back they can stand for two instants. */
function isSameHour({ day, time }: TimeDraft, other: TimeDraft): boolean {
  return time === other.time && day?.toString() === other.day?.toString();
}

/** What was changed in the form, and nothing else. */
type Changes = Partial<TimeDraft>;

interface MoveFormState {
  form: DraftForm<Changes, TimeErrors, AppointmentSaved>;
  /** What the fields show, which is what is sent. */
  draft: TimeDraft;
}

/**
 * The session's time as it is typed anew. What nobody touched follows the session: when it was moved elsewhere
 * while the form was open, saving another field does not take it back.
 */
function useMoveForm({ session, agenda, desk }: Moving): MoveFormState {
  const { artists, timeZone } = agenda;
  const current = draftOf(session, timeZone);
  const form = useDraftForm<Changes, TimeErrors, AppointmentMove, AppointmentSaved>({
    start: {},
    check: (changes) => {
      const draft = { ...current, ...changes };
      const { errors, ...typed } = checkTime(draft, timeZone);
      const artist = draft.artist === session.artistId ? {} : { artistId: draft.artist };
      const start = isSameHour(draft, current) ? { startsAt: new Date(session.startsAt).toISOString() } : {};
      return "when" in typed ? { errors, input: { ...typed.when, ...start, ...artist } } : { errors };
    },
    send: (input) => moveSession(session.id, input),
    // With one artist there is no field to say it on.
    refused: (code) =>
      code === "artist_not_found" && artists.length === 1 ? undefined : TIME_REFUSALS[code ?? ""]?.(),
    onSaved: ({ appointment, warnings }, sent) => {
      desk.store(appointment);
      desk.finish(m.session_moved(), warnings);
      return sent;
    },
    onFailed: desk.recheck,
    failed: failureText,
  });
  return { form, draft: { ...current, ...form.draft } };
}

export type { Moving };
export { useMoveForm };
