import { parseDate } from "@internationalized/date";
import { useRef } from "react";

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

/** The session's time as it is typed anew. */
function useMoveForm({ session, agenda, desk }: Moving): DraftForm<TimeDraft, TimeErrors, AppointmentSaved> {
  const { artists, timeZone } = agenda;
  // The session as it was when the form opened: against a newer one, an artist nobody touched would look changed.
  const opened = useRef(session);
  return useDraftForm<TimeDraft, TimeErrors, AppointmentMove, AppointmentSaved>({
    start: draftOf(session, timeZone),
    check: (draft) => {
      const { errors, ...typed } = checkTime(draft, timeZone);
      const artist = draft.artist === opened.current.artistId ? {} : { artistId: draft.artist };
      return "when" in typed ? { errors, input: { ...typed.when, ...artist } } : { errors };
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
}

export type { Moving };
export { useMoveForm };
