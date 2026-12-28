import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { SessionDetail } from "./SessionDetail.tsx";

/** `/app/agenda/{id}`: one session, and what the studio, or the guest whose it is, does with it. */
function SessionPage({ appointmentId }: { appointmentId: string }): ReactElement {
  const { studio } = useActiveSession();
  // Until the session is here and says whose it is.
  useDocumentTitle(`${m.nav_agenda()} · ${studio.name}`);
  return <SessionDetail key={appointmentId} studio={studio} appointmentId={appointmentId} />;
}

export { SessionPage };
