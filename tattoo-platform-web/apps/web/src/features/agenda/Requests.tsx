import type { ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import { m } from "@/paraglide/messages.js";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { DeclineDialog } from "./DeclineDialog.tsx";
import { RequestRow } from "./RequestRow.tsx";
import { declineButtonId } from "./requestText.ts";
import { SessionNote } from "./SessionNote.tsx";
import { whenText } from "./sessionText.ts";
import { useRequestAnswers } from "./useRequestAnswers.ts";

const HEADING_ID = "agenda-requests";

interface RequestsProps {
  studioSlug: string;
  agenda: AgendaDays;
  /** The artists' names by their ids; undefined where whose request it is is plain. */
  names: ReadonlyMap<string, string> | undefined;
}

/** The open requests, whatever the week shown, and what the answers given here came to; nothing without either. */
function Requests({ studioSlug, agenda, names }: RequestsProps): ReactElement | undefined {
  const { bookingPaused, requests, timeZone, today } = agenda;
  const { said, over, answered, failed } = useRequestAnswers(studioSlug);
  const [declining, setDeclining] = useState<Appointment>();
  const [isOpen, setIsOpen] = useState(false);
  // oxlint-disable-next-line unicorn/no-null -- as `useRef` types an element
  const openerRef = useRef<HTMLElement>(null);
  const openDecline = useCallback((request: Appointment) => {
    openerRef.current = document.querySelector<HTMLElement>(`#${CSS.escape(declineButtonId(request.id))}`);
    setDeclining(request);
    setIsOpen(true);
  }, []);
  const overtaken = useCallback(
    (error: Error) => {
      if (declining !== undefined) {
        failed(declining, error);
      }
    },
    [declining, failed],
  );
  const waiting = requests.filter(({ id }) => !over.has(id));
  if (waiting.length === 0 && said.length === 0 && !bookingPaused && !isOpen) {
    return undefined;
  }
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <h2 id={HEADING_ID} className="text-xl font-semibold">
          {m.requests_title()}
        </h2>
        <p className="max-w-(--container-prose) text-base text-muted-foreground">
          {bookingPaused ? m.requests_paused() : m.requests_lead()}
        </p>
      </div>
      {said.map((each) => (
        <SessionNote key={each.turn} said={each} />
      ))}
      {waiting.length === 0 ? undefined : (
        <ul className="divide-y divide-border border-y border-border">
          {waiting.map((request) => (
            <RequestRow
              key={request.id}
              request={request}
              when={whenText(request, timeZone, today)}
              artist={names?.get(request.artistId)}
              answered={answered}
              failed={failed}
              onDecline={openDecline}
            />
          ))}
        </ul>
      )}
      {declining === undefined ? undefined : (
        <DeclineDialog
          request={declining}
          when={whenText(declining, timeZone, today)}
          isOpen={isOpen}
          onOpenChange={setIsOpen}
          openerRef={openerRef}
          onDeclined={answered}
          onOvertaken={overtaken}
        />
      )}
    </section>
  );
}

export { Requests };
