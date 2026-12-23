import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import type { RequestRowProps } from "./RequestRow.tsx";
import { RequestRow } from "./RequestRow.tsx";
import { SessionNote } from "./SessionNote.tsx";
import type { Answers } from "./useRequestAnswers.ts";

const HEADING_ID = "agenda-requests";

interface RequestListProps
  extends Pick<RequestRowProps, "answered" | "failed" | "fateOf" | "onDecline" | "studioSlug">, Pick<Answers, "said"> {
  agenda: AgendaDays;
  /** The requests that still wait for an answer. */
  waiting: readonly Appointment[];
  /** The artists' names by their ids; undefined where whose request it is is plain. */
  names: ReadonlyMap<string, string> | undefined;
}

/** What the section is for, or that no more requests come in; undefined when there is nothing left to answer. */
function leadText(isPaused: boolean, isEmpty: boolean): string | undefined {
  if (isPaused) {
    return m.requests_paused();
  }
  return isEmpty ? undefined : m.requests_lead();
}

/** The open requests under their heading, and what the answers given here came to. */
function RequestList({
  studioSlug,
  agenda,
  waiting,
  said,
  names,
  fateOf,
  answered,
  failed,
  onDecline,
}: RequestListProps): ReactElement {
  const lead = leadText(agenda.bookingPaused, waiting.length === 0);
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <h2 id={HEADING_ID} className="text-xl font-semibold">
          {m.requests_title()}
        </h2>
        {lead === undefined ? undefined : (
          <p className="max-w-(--container-prose) text-base text-muted-foreground">{lead}</p>
        )}
      </div>
      {said.map((each) => (
        <SessionNote key={each.turn} said={each} />
      ))}
      {waiting.length === 0 ? undefined : (
        <ul className="divide-y divide-border border-y border-border">
          {waiting.map((request) => (
            <RequestRow
              key={request.id}
              studioSlug={studioSlug}
              request={request}
              zone={agenda}
              artist={names?.get(request.artistId)}
              fateOf={fateOf}
              answered={answered}
              failed={failed}
              onDecline={onDecline}
            />
          ))}
        </ul>
      )}
    </section>
  );
}

export type { RequestListProps };
export { RequestList };
