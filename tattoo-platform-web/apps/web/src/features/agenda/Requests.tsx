import type { ReactElement } from "react";
import { useCallback, useMemo, useRef, useState } from "react";

import type { Appointment } from "./agendaQueries.ts";
import { DeclineDialog } from "./DeclineDialog.tsx";
import type { RequestListProps } from "./RequestList.tsx";
import { RequestList } from "./RequestList.tsx";
import { declineButtonId } from "./requestText.ts";
import { whenText } from "./sessionText.ts";
import { useRequestAnswers } from "./useRequestAnswers.ts";
import { useRequestFate } from "./useRequestFate.ts";
import type { Fate } from "./useSaid.ts";

/** The open requests, whatever the week shown, and what the answers given here came to; nothing without either. */
function Requests({
  studioSlug,
  agenda,
  names,
}: Pick<RequestListProps, "agenda" | "names" | "studioSlug">): ReactElement {
  const { bookingPauseReason, requests, timeZone, today } = agenda;
  const { said, over, answered, failed } = useRequestAnswers(studioSlug);
  const fateOf = useRequestFate(studioSlug, agenda);
  const [declining, setDeclining] = useState<Appointment>();
  const [isOpen, setIsOpen] = useState(false);
  // oxlint-disable-next-line unicorn/no-null -- as `useRef` types an element
  const openerRef = useRef<HTMLElement>(null);
  const openDecline = useCallback((request: Appointment) => {
    openerRef.current = document.querySelector<HTMLElement>(`#${CSS.escape(declineButtonId(request.id))}`);
    setDeclining(request);
    setIsOpen(true);
  }, []);
  const declineOver = useCallback(
    (fate: Fate) => {
      if (declining !== undefined) {
        answered(declining, fate);
      }
    },
    [answered, declining],
  );
  const waiting = useMemo(() => requests.filter(({ id }) => !over.has(id)), [over, requests]);
  const isShown = waiting.length > 0 || said.length > 0 || bookingPauseReason !== undefined;
  return (
    <>
      {isShown ? (
        <RequestList
          studioSlug={studioSlug}
          agenda={agenda}
          waiting={waiting}
          said={said}
          names={names}
          fateOf={fateOf}
          answered={answered}
          failed={failed}
          onDecline={openDecline}
        />
      ) : undefined}
      {/* Apart from the list: a request that leaves it meanwhile does not take what is being typed with it. */}
      {declining === undefined ? undefined : (
        <DeclineDialog
          request={declining}
          when={whenText(declining, timeZone, today)}
          isOpen={isOpen}
          onOpenChange={setIsOpen}
          openerRef={openerRef}
          fateOf={fateOf}
          onDeclined={answered}
          onOver={declineOver}
        />
      )}
    </>
  );
}

export { Requests };
