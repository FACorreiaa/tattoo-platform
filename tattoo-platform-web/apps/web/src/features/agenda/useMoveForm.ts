import { parseDate } from "@internationalized/date";

import { dayInStudio, formatInStudio } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

import type { Agenda, Appointment } from "./agendaQueries.ts";
import type { Reach } from "./clientNews.ts";
import { canChooseMail, isAhead, newsByHand, reachOf } from "./clientNews.ts";
import type { AppointmentMove, AppointmentSaved } from "./sessionQueries.ts";
import { moveSession } from "./sessionQueries.ts";
import type { TimeDraft, TimeErrors } from "./sessionTime.ts";
import { checkTime, startOf, TIME_REFUSALS } from "./sessionTime.ts";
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

interface MoveDraft extends TimeDraft {
  /** The client is told of it. */
  isTold: boolean;
}

/** What was changed in the form, and nothing else. */
type Changes = Partial<MoveDraft>;

interface MoveFormState {
  form: DraftForm<Changes, TimeErrors, AppointmentSaved>;
  /** What the fields show, which is what is sent. */
  draft: MoveDraft;
  /** How the client would hear of the new time; undefined for one in the past. */
  reach: Reach | undefined;
}

/**
 * The session's time as it is typed anew. What nobody touched follows the session: when it was moved elsewhere
 * while the form was open, saving another field does not take it back.
 */
function useMoveForm({ session, agenda, desk }: Moving): MoveFormState {
  const { artists, timeZone } = agenda;
  const current = { ...draftOf(session, timeZone), isTold: true };
  const reachAt = (startsAt: string | undefined): Reach | undefined =>
    startsAt === undefined || isAhead(startsAt) ? reachOf(session) : undefined;
  const form = useDraftForm<Changes, TimeErrors, AppointmentMove, AppointmentSaved>({
    start: {},
    check: (changes) => {
      const draft = { ...current, ...changes };
      const { errors, ...typed } = checkTime(draft, timeZone);
      const artist = draft.artist === session.artistId ? {} : { artistId: draft.artist };
      if (!("when" in typed)) {
        return { errors };
      }
      const startsAt = isSameHour(draft, current) ? new Date(session.startsAt).toISOString() : typed.when.startsAt;
      const notify = canChooseMail(reachAt(startsAt)) ? { notifyClient: draft.isTold } : {};
      return { errors, input: { ...typed.when, startsAt, ...artist, ...notify } };
    },
    send: (input) => moveSession(session.id, input),
    refused: (code) => {
      // A request also has to leave the client time to hear of the answer.
      if (code === "invalid_time" && session.status === "requested") {
        return { day: m.request_error_time() };
      }
      // With one artist there is no field to say it on.
      return code === "artist_not_found" && artists.length === 1 ? undefined : TIME_REFUSALS[code ?? ""]?.();
    },
    onSaved: ({ appointment, warnings }, sent) => {
      desk.store(appointment);
      // Moved to where it was already, it did not change, and there is nothing to tell.
      const news = appointment.revision === session.revision ? undefined : newsByHand(appointment, "moved");
      desk.finish({ text: m.session_moved(), warnings, news });
      return sent;
    },
    onFailed: desk.recheck,
    failed: failureText,
  });
  const draft = { ...current, ...form.draft };
  return { form, draft, reach: reachAt(startOf(draft, timeZone)) };
}

export type { Moving };
export { useMoveForm };
