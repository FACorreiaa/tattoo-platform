import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import type { Intake } from "@/features/intakes/intakeQueries.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";

import { todayQuery } from "./agendaDays.ts";
import { STATUS_LABELS } from "./agendaText.ts";
import { PAGE_LINK } from "./pageLink.ts";
import { startText } from "./sessionText.ts";

interface LeadSessionProps {
  studioSlug: string;
  appointment: NonNullable<Intake["appointment"]>;
}

/** A lead's session on its card: when it is in the studio, once the zone is known, and how it stands. */
function LeadSession({ studioSlug, appointment }: LeadSessionProps): ReactElement {
  const { id, startsAt, status } = appointment;
  const { data } = useQuery(todayQuery(studioSlug));
  const params = useMemo(() => ({ appointmentId: id }), [id]);
  const label = STATUS_LABELS[status];
  return (
    <p className="flex flex-wrap items-center gap-x-3">
      <Link to="/app/agenda/$appointmentId" params={params} className={PAGE_LINK}>
        {data === undefined
          ? m.session_open()
          : m.inbox_session({ when: startText(startsAt, data.timeZone, data.today) })}
      </Link>
      {label === undefined ? undefined : <Badge>{label()}</Badge>}
    </p>
  );
}

export { LeadSession };
