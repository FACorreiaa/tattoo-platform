import type { ReactElement } from "react";

import { MoveForm } from "./MoveForm.tsx";
import { RequestButtons } from "./RequestButtons.tsx";
import { RequestEnd } from "./RequestEnd.tsx";
import type { SessionWorkProps } from "./SessionWork.tsx";

/** What a request waits for: an answer, or a time it is moved to first; or how it ended without one. */
function RequestWork({ session, agenda, desk }: SessionWorkProps): ReactElement {
  if (session.status !== "requested") {
    return <RequestEnd session={session} />;
  }
  if (desk.panel === "move") {
    return <MoveForm session={session} agenda={agenda} desk={desk} />;
  }
  return <RequestButtons session={session} agenda={agenda} desk={desk} />;
}

export { RequestWork };
