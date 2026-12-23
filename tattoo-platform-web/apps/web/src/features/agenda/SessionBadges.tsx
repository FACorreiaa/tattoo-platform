import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { STATUS_LABELS } from "./agendaText.ts";

/** How a session stands, and that it is over the artist's time off. */
function SessionBadges({ session }: { session: Pick<Appointment, "conflict" | "status"> }): ReactElement {
  const label = STATUS_LABELS[session.status];
  return (
    <>
      {label === undefined ? undefined : <Badge>{label()}</Badge>}
      {session.conflict ? <Badge>{m.agenda_conflict()}</Badge> : undefined}
    </>
  );
}

export { SessionBadges };
