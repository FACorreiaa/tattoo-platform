import type { ReactElement } from "react";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { CompleteForm } from "./CompleteForm.tsx";
import { MoveForm } from "./MoveForm.tsx";
import { actionsOf, isClosed } from "./sessionActions.ts";
import { SessionButtons } from "./SessionButtons.tsx";
import { whenText } from "./sessionText.ts";
import { useHasStarted } from "./useHasStarted.ts";
import type { SessionDesk } from "./useSessionDesk.ts";

interface SessionWorkProps {
  session: Appointment;
  agenda: AgendaDays;
  desk: SessionDesk;
}

/** The session's buttons, or the form that one of them opened. Nothing once it is called off. */
function SessionWork({ session, agenda, desk }: SessionWorkProps): ReactElement | undefined {
  const actions = actionsOf(session, useHasStarted(session.startsAt));
  if (isClosed(session)) {
    return undefined;
  }
  // A read may have changed what can be done while a form was open.
  if (desk.panel === "move" && actions.canChange) {
    return <MoveForm session={session} agenda={agenda} desk={desk} />;
  }
  if (desk.panel === "complete" && actions.canComplete) {
    return <CompleteForm session={session} desk={desk} />;
  }
  const when = whenText(session, agenda.timeZone, agenda.today);
  return <SessionButtons session={session} when={when} actions={actions} desk={desk} />;
}

export { SessionWork };
