import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import type { Intake } from "@/features/intakes/intakeQueries.ts";
import { sizeLabel } from "@/features/intakes/intakeText.ts";
import { searchFor } from "@/features/intakes/statusFilter.ts";
import { ZONE_LABELS } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";

import { PAGE_LINK } from "./pageLink.ts";
import { isClosed } from "./sessionActions.ts";

/** To the lead's card, whose way back goes to the inbox it is in. */
function LeadLink({ lead }: { lead: Intake }): ReactElement {
  const params = useMemo(() => ({ intakeId: lead.id }), [lead.id]);
  const search = useMemo(() => searchFor(lead.status), [lead.status]);
  return (
    <Link to="/app/intakes/$intakeId" params={params} search={search} className={PAGE_LINK}>
      {m.session_lead_open()}
    </Link>
  );
}

/** An archived lead takes no session: the API refuses it until it is restored. */
function LeadArchived({ lead }: { lead: Intake }): ReactElement {
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-2">
      <p className="text-base text-muted-foreground">{m.session_lead_archived()}</p>
      <LeadLink lead={lead} />
    </div>
  );
}

/** The session that the lead has already, when that one was not called off. */
function BookedAlready({ appointmentId }: { appointmentId: string }): ReactElement {
  const params = useMemo(() => ({ appointmentId }), [appointmentId]);
  return (
    <div className="flex flex-col">
      <p className="text-base text-foreground">{m.session_lead_booked()}</p>
      <Link to="/app/agenda/$appointmentId" params={params} className={PAGE_LINK}>
        {m.session_open()}
      </Link>
    </div>
  );
}

/** The lead that the session is for, in place of the client's fields: who asks, and what for. */
function LeadSummary({ lead }: { lead: Intake }): ReactElement {
  const { appointment, heightCm, idea, name, placement, styleName, widthCm } = lead;
  const facts = [styleName, ZONE_LABELS[placement.zone](), sizeLabel(widthCm, heightCm)];
  return (
    <section aria-labelledby="session-lead" className="flex flex-col gap-2 rounded-md bg-card p-4">
      <h2 id="session-lead" className="text-sm font-medium text-muted-foreground">
        {m.session_lead_title()}
      </h2>
      <p className="text-base font-semibold wrap-anywhere">{name}</p>
      <p className="text-sm wrap-anywhere text-muted-foreground">
        {facts.filter((fact) => fact !== undefined).join(" · ")}
      </p>
      <p className="line-clamp-3 text-base wrap-anywhere">{idea}</p>
      <LeadLink lead={lead} />
      {appointment === undefined || isClosed(appointment) ? undefined : (
        <BookedAlready appointmentId={appointment.id} />
      )}
    </section>
  );
}

export { LeadArchived, LeadSummary };
