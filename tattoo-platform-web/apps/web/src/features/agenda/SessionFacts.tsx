import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { artistLabel } from "./artistForm.ts";
import { Fact } from "./Fact.tsx";
import { dayText, depositText, hoursText, priceText } from "./sessionText.ts";
import { TimeLeftFact } from "./TimeLeftFact.tsx";
import type { OneSession } from "./useSession.ts";
import { WhoFacts } from "./WhoFacts.tsx";

/** When, who, what for, how much, and what was written about it. */
function SessionFacts({ session, agenda }: OneSession): ReactElement {
  const { artists, timeZone, today } = agenda;
  const { artistId, clientNote, internalNote, serviceName } = session;
  const artist = artists.find(({ userId }) => userId === artistId);
  return (
    <dl className="divide-y divide-border border-y border-border">
      <TimeLeftFact session={session} />
      <Fact label={m.session_when()}>
        {`${dayText(session, timeZone, today)}, `}
        <span className="whitespace-nowrap">{hoursText(session, timeZone)}</span>
      </Fact>
      <Fact label={m.session_service_label()}>{serviceName}</Fact>
      <Fact label={m.agenda_artist()}>{artist === undefined ? m.agenda_artist_gone() : artistLabel(artist)}</Fact>
      <Fact label={m.session_price()}>{priceText(session)}</Fact>
      <Fact label={m.session_deposit()}>{depositText(session)}</Fact>
      <WhoFacts session={session} />
      <Fact label={m.session_client_note()}>{clientNote}</Fact>
      <Fact label={m.session_note_label()}>{internalNote}</Fact>
    </dl>
  );
}

export { SessionFacts };
