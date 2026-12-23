import type { ReactElement } from "react";

import { CompleteForm } from "./CompleteForm.tsx";
import { MoveForm } from "./MoveForm.tsx";
import { RequestWork } from "./RequestWork.tsx";
import { actionsOf, isRequest } from "./sessionActions.ts";
import { SessionButtons } from "./SessionButtons.tsx";
import { whenText } from "./sessionText.ts";
import { useHasStarted } from "./useHasStarted.ts";
import type { OneSession } from "./useSession.ts";
import type { SessionDesk } from "./useSessionDesk.ts";

interface SessionWorkProps extends OneSession {
  desk: SessionDesk;
  /** It is a request that ran out on this page, and was not read since. */
  isLapsed: boolean;
}

/** The session's buttons, or the form that one of them opened. Nothing once it is called off. */
function SessionWork({ session, agenda, desk, isLapsed }: SessionWorkProps): ReactElement | undefined {
  const actions = actionsOf(session, useHasStarted(session.startsAt));
  if (isRequest(session)) {
    return <RequestWork session={session} agenda={agenda} desk={desk} isLapsed={isLapsed} />;
  }
  if (session.status === "cancelled") {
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

export type { SessionWorkProps };
export { SessionWork };
