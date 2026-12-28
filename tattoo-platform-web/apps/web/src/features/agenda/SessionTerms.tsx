import type { ReactElement } from "react";

import { useIsGuest } from "@/features/session/activeSession.ts";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { ClientForm } from "./ClientForm.tsx";
import { DepositPaid } from "./DepositPaid.tsx";
import { EditTerms } from "./EditTerms.tsx";
import { isClosed } from "./sessionActions.ts";
import { SessionFacts } from "./SessionFacts.tsx";
import type { SessionDesk } from "./useSessionDesk.ts";

interface SessionTermsProps {
  studioSlug: string;
  session: Appointment;
  agenda: AgendaDays;
  desk: SessionDesk;
}

/** What was agreed, the parts of it that staff change without touching the time, and the form the client sent. */
function SessionTerms({ studioSlug, session, agenda, desk }: SessionTermsProps): ReactElement {
  const isGuest = useIsGuest();
  const canEdit = !isGuest && !isClosed(session);
  return (
    <>
      <div className="flex flex-col gap-4">
        <SessionFacts session={session} agenda={agenda} />
        {canEdit && session.depositCents > 0 ? <DepositPaid session={session} desk={desk} /> : undefined}
        {canEdit ? <EditTerms session={session} desk={desk} /> : undefined}
      </div>
      <ClientForm studioSlug={studioSlug} session={session} agenda={agenda} />
    </>
  );
}

export { SessionTerms };
