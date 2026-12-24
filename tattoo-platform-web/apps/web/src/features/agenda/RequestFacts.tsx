import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { PAGE_LINK } from "./pageLink.ts";
import { contactText, timeLeftText } from "./requestText.ts";
import { SessionClient } from "./SessionLinks.tsx";
import { useMinutesLeft } from "./useMinutesLeft.ts";

interface RequestFactsProps {
  request: Appointment;
  when: string;
  artist: string | undefined;
}

/** Who asks, which opens the request, then when, what for, how to reach them, what they wrote and the time left. */
function RequestFacts({ request, when, artist }: RequestFactsProps): ReactElement {
  const { client, clientNote, conflict, id, serviceName } = request;
  const minutes = useMinutesLeft(request);
  const params = useMemo(() => ({ appointmentId: id }), [id]);
  const contact = contactText(request);
  const left = timeLeftText(minutes);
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
      {contact === undefined && client !== undefined ? (
        <SessionClient id={client.id}>{m.request_client_open({ name: client.name })}</SessionClient>
      ) : undefined}
      {clientNote === undefined ? undefined : (
        <p className="line-clamp-3 text-sm wrap-anywhere">
          <span className="text-muted-foreground">{`${m.session_client_note()}: `}</span>
          {clientNote}
        </p>
      )}
      {left === undefined ? undefined : (
        <p className="text-sm text-muted-foreground tabular-nums">{`${m.request_time_left()}: ${left}`}</p>
      )}
    </div>
  );
}

export { RequestFacts };
