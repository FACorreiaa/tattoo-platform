import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { Fact } from "./Fact.tsx";
import { contactText } from "./requestText.ts";
import { SessionClient, SessionLead } from "./SessionLinks.tsx";

/** Whose session it is: the client, or the contact of someone who is not one yet, and the lead it came from. */
function WhoFacts({ session }: { session: Appointment }): ReactElement {
  const { client, intakeId } = session;
  return (
    <>
      <Fact label={m.session_client_label()}>
        {client === undefined ? undefined : <SessionClient id={client.id}>{client.name}</SessionClient>}
      </Fact>
      <Fact label={m.session_contact()}>{client === undefined ? contactText(session) : undefined}</Fact>
      <Fact label={m.session_lead_title()}>
        {intakeId === undefined ? undefined : <SessionLead intakeId={intakeId} />}
      </Fact>
    </>
  );
}

export { WhoFacts };
