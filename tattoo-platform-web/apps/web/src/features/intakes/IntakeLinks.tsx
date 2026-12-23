import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

function ClientLink({ clientId }: { clientId: string }): ReactElement {
  const params = useMemo(() => ({ clientId }), [clientId]);
  return (
    <Link to="/app/clients/$clientId" params={params} className={linkButtonStyles("ghost")}>
      {m.inbox_view_client()}
    </Link>
  );
}

/** Books a session for the request. Ghost: the card's one primary action is the reply. */
function BookLink({ intakeId }: { intakeId: string }): ReactElement {
  const search = useMemo(() => ({ lead: intakeId }), [intakeId]);
  return (
    <Link to="/app/agenda/new" search={search} className={linkButtonStyles("ghost")}>
      {m.session_book()}
    </Link>
  );
}

export { BookLink, ClientLink };
