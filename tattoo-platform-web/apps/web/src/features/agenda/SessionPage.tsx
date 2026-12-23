import type { ReactElement } from "react";
import { useCallback } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";

import { SessionDetail } from "./SessionDetail.tsx";
import { StaffPage } from "./StaffPage.tsx";

/** `/app/agenda/{id}`, for staff: one session, and what the studio does with it. */
function SessionPage({ appointmentId }: { appointmentId: string }): ReactElement {
  const detail = useCallback(
    ({ studio }: ActiveSession) => <SessionDetail key={appointmentId} studio={studio} appointmentId={appointmentId} />,
    [appointmentId],
  );
  return <StaffPage title={m.nav_agenda()}>{detail}</StaffPage>;
}

export { SessionPage };
