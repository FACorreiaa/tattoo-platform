import type { ReactElement } from "react";

import { MoveForm } from "./MoveForm.tsx";
import { RequestButtons } from "./RequestButtons.tsx";
import { RequestEnd } from "./RequestEnd.tsx";
import { whenText } from "./sessionText.ts";
import type { SessionWorkProps } from "./SessionWork.tsx";

/** What a request waits for: an answer, or a time it is moved to first; or how it ended without one. */
function RequestWork({ session, agenda, desk, isLapsed }: SessionWorkProps): ReactElement {
  if (session.status !== "requested") {
    return <RequestEnd session={session} isLapsed={isLapsed} />;
  }
  if (desk.panel === "move") {
    return <MoveForm session={session} agenda={agenda} desk={desk} />;
  }
  return <RequestButtons session={session} when={whenText(session, agenda.timeZone, agenda.today)} desk={desk} />;
}

export { RequestWork };
