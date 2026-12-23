import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { isClosed } from "@/features/agenda/sessionActions.ts";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import type { Intake } from "./intakeQueries.ts";

function ClientLink({ clientId }: { clientId: string }): ReactElement {
  const params = useMemo(() => ({ clientId }), [clientId]);
  return (
    <Link to="/app/clients/$clientId" params={params} className={linkButtonStyles("ghost")}>
      {m.inbox_view_client()}
    </Link>
  );
}

/** Until it has a session, or again once that one is cancelled, declined or expired. */
function canBook({ appointment, status }: Intake): boolean {
  const isCalledOff = appointment !== undefined && isClosed(appointment);
  return status === "new" || status === "replied" || (status === "booked" && isCalledOff);
}

/** Books a session for the request, while it can have one. Ghost: the card's one primary action is the reply. */
function BookLink({ intake }: { intake: Intake }): ReactElement | undefined {
  const search = useMemo(() => ({ lead: intake.id }), [intake.id]);
  return canBook(intake) ? (
    <Link to="/app/agenda/new" search={search} className={linkButtonStyles("ghost")}>
      {m.session_book()}
    </Link>
  ) : undefined;
}

export { BookLink, ClientLink };
