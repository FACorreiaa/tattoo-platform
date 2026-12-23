import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { PAGE_LINK } from "./pageLink.ts";
import { contactText, timeLeftText } from "./requestText.ts";

interface RequestFactsProps {
  request: Appointment;
  when: string;
  artist: string | undefined;
  /** What is left to answer in; 0 once the time is up. */
  minutes: number | undefined;
}

/** Who asks, which opens the request, then when, what for, how to reach them, and what they wrote. */
function RequestFacts({ request, when, artist, minutes = 0 }: RequestFactsProps): ReactElement {
  const { clientNote, conflict, id, serviceName } = request;
  const params = useMemo(() => ({ appointmentId: id }), [id]);
  const contact = contactText(request);
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-1">
      <div className="flex flex-wrap items-center gap-x-3">
        <Link to="/app/agenda/$appointmentId" params={params} className={`${PAGE_LINK} wrap-anywhere`}>
          {personOf(request)}
        </Link>
        {conflict ? <Badge>{m.agenda_conflict()}</Badge> : undefined}
      </div>
      <p className="text-base">{when}</p>
      <p className="text-base wrap-anywhere">{artist === undefined ? serviceName : `${serviceName} · ${artist}`}</p>
      {contact === undefined ? undefined : <p className="text-sm wrap-anywhere text-muted-foreground">{contact}</p>}
      {clientNote === undefined ? undefined : (
        <p className="line-clamp-3 text-sm wrap-anywhere">
          <span className="text-muted-foreground">{`${m.session_client_note()}: `}</span>
          {clientNote}
        </p>
      )}
      <p className="text-sm text-muted-foreground tabular-nums">
        {minutes === 0 ? m.request_lapsed() : `${m.request_time_left()}: ${timeLeftText(minutes)}`}
      </p>
    </div>
  );
}

export { RequestFacts };
