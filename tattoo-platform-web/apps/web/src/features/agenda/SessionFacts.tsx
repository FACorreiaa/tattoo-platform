import type { ReactElement, ReactNode } from "react";

import { formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { artistLabel } from "./artistForm.ts";
import { isClosed } from "./sessionActions.ts";
import { SessionClient, SessionLead } from "./SessionLinks.tsx";
import { dayText, hoursText, priceText } from "./sessionText.ts";

/** The deposit; where there is no box to say that it is paid, with that. */
function depositText(session: Appointment): string | undefined {
  if (session.depositCents === 0) {
    return undefined;
  }
  const amount = formatCents(session.depositCents);
  return isClosed(session) && session.depositPaid ? m.session_deposit_paid_fact({ amount }) : amount;
}

function Fact({ label, children }: { label: string; children: ReactNode }): ReactElement | undefined {
  return children === undefined ? undefined : (
    <div className="flex flex-col gap-1 py-3 sm:grid sm:grid-cols-3 sm:gap-6">
      <dt className="text-sm font-medium text-muted-foreground">{label}</dt>
      <dd className="text-base wrap-anywhere whitespace-pre-line text-foreground sm:col-span-2">{children}</dd>
    </div>
  );
}

/** When, who, what for, how much, and what was written about it. */
function SessionFacts({ session, agenda }: { session: Appointment; agenda: AgendaDays }): ReactElement {
  const { artists, timeZone, today } = agenda;
  const { artistId, client, clientNote, intakeId, internalNote, serviceName } = session;
  const artist = artists.find(({ userId }) => userId === artistId);
  return (
    <dl className="divide-y divide-border border-y border-border">
      <Fact label={m.session_when()}>
        {`${dayText(session, timeZone, today)}, `}
        <span className="whitespace-nowrap">{hoursText(session, timeZone)}</span>
      </Fact>
      <Fact label={m.session_service_label()}>{serviceName}</Fact>
      <Fact label={m.agenda_artist()}>{artist === undefined ? undefined : artistLabel(artist)}</Fact>
      <Fact label={m.session_price()}>{priceText(session)}</Fact>
      <Fact label={m.session_deposit()}>{depositText(session)}</Fact>
      <Fact label={m.session_client_label()}>
        {client === undefined ? undefined : <SessionClient id={client.id} name={client.name} />}
      </Fact>
      <Fact label={m.session_lead_title()}>
        {intakeId === undefined ? undefined : <SessionLead intakeId={intakeId} />}
      </Fact>
      <Fact label={m.session_client_note()}>{clientNote}</Fact>
      <Fact label={m.session_note_label()}>{internalNote}</Fact>
    </dl>
  );
}

export { SessionFacts };
