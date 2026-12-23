import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { PAGE_LINK } from "./pageLink.ts";

/** The client's own page. */
function SessionClient({ id, children }: { id: string; children: ReactNode }): ReactElement {
  const params = useMemo(() => ({ clientId: id }), [id]);
  return (
    <Link to="/app/clients/$clientId" params={params} className={PAGE_LINK}>
      {children}
    </Link>
  );
}

/** The request it came from. */
function SessionLead({ intakeId }: { intakeId: string }): ReactElement {
  const params = useMemo(() => ({ intakeId }), [intakeId]);
  return (
    <Link to="/app/intakes/$intakeId" params={params} className={PAGE_LINK}>
      {m.session_lead_open()}
    </Link>
  );
}

export { SessionClient, SessionLead };
