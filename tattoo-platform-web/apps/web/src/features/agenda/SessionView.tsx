import type { ReactElement } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { SessionFacts } from "./SessionFacts.tsx";
import { SessionHeader } from "./SessionHeader.tsx";
import { SessionNote } from "./SessionNote.tsx";
import type { AppointmentWarning } from "./sessionQueries.ts";

const HEADING_ID = "session-title";

interface SessionViewProps {
  studio: ActiveSession["studio"];
  session: Appointment;
  agenda: AgendaDays;
  /** The warnings of the booking that led here; undefined when none did. */
  booked: readonly AppointmentWarning[] | undefined;
}

/** One session: who it is for, how it stands, and what was agreed. */
function SessionView({ studio, session, agenda, booked }: SessionViewProps): ReactElement {
  return (
    <article aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      <SessionHeader id={HEADING_ID} studioName={studio.name} session={session} />
      {booked === undefined ? undefined : <SessionNote done={m.session_booked()} warnings={booked} />}
      <SessionFacts session={session} agenda={agenda} />
    </article>
  );
}

export { SessionView };
