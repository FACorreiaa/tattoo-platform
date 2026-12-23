import type { ReactElement } from "react";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { DepositPaid } from "./DepositPaid.tsx";
import { EditTerms } from "./EditTerms.tsx";
import { isClosed } from "./sessionActions.ts";
import { SessionFacts } from "./SessionFacts.tsx";
import type { SessionDesk } from "./useSessionDesk.ts";

interface SessionTermsProps {
  session: Appointment;
  agenda: AgendaDays;
  desk: SessionDesk;
}

/** What was agreed, and the parts of it that change without touching the time. */
function SessionTerms({ session, agenda, desk }: SessionTermsProps): ReactElement {
  if (isClosed(session)) {
    return <SessionFacts session={session} agenda={agenda} />;
  }
  return (
    <div className="flex flex-col gap-4">
      <SessionFacts session={session} agenda={agenda} />
      {session.depositCents > 0 ? <DepositPaid session={session} desk={desk} /> : undefined}
      <EditTerms session={session} desk={desk} />
    </div>
  );
}

export { SessionTerms };
