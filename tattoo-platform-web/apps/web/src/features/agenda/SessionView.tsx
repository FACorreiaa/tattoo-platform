import type { ReactElement } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { SessionHeader } from "./SessionHeader.tsx";
import { SessionNote } from "./SessionNote.tsx";
import type { AppointmentWarning } from "./sessionQueries.ts";
import { SessionTerms } from "./SessionTerms.tsx";
import { SessionWork } from "./SessionWork.tsx";
import { useSessionDesk } from "./useSessionDesk.ts";

const HEADING_ID = "session-title";

interface SessionViewProps {
  studio: ActiveSession["studio"];
  session: Appointment;
  agenda: AgendaDays;
  /** The warnings of the booking that led here; undefined when none did. */
  booked: readonly AppointmentWarning[] | undefined;
}

/** One session: who it is for, how it stands, what can be done with it, and what was agreed. */
function SessionView({ studio, session, agenda, booked }: SessionViewProps): ReactElement {
  const desk = useSessionDesk(studio.slug, session, booked);
  const { said } = desk;
  return (
    <article aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      <SessionHeader id={HEADING_ID} studioName={studio.name} session={session} />
      {said === undefined ? undefined : <SessionNote key={said.turn} said={said} />}
      <SessionWork session={session} agenda={agenda} desk={desk} />
      <SessionTerms session={session} agenda={agenda} desk={desk} />
    </article>
  );
}

export { SessionView };
