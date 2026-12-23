import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { DeclineRequest } from "./DeclineRequest.tsx";
import { MoveButton } from "./MoveButton.tsx";
import { useConfirmRequest } from "./useConfirmRequest.ts";
import type { Note } from "./useSaid.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import { WhatsAppLink } from "./WhatsAppLink.tsx";

interface RequestButtonsProps {
  session: Appointment;
  /** When it is for, in the studio. */
  when: string;
  desk: SessionDesk;
}

/** The answer to a request: yes, no, or another time, which leaves it to be answered. */
function RequestButtons({ session, when, desk }: RequestButtonsProps): ReactElement {
  const { store, finish, fail } = desk;
  const { confirm, isPending } = useConfirmRequest(session.id, {
    onConfirmed: (after, note) => {
      store(after);
      finish(note);
    },
    onFailed: fail,
  });
  const declined = useCallback(
    (after: Appointment, note: Note) => {
      store(after);
      // The page itself has the message to send by hand, for as long as it is a declined request.
      finish({ ...note, news: undefined });
    },
    [finish, store],
  );
  const { whatsappUrl } = session;
  return (
    <div className="flex flex-wrap gap-3">
      <Button variant="primary" isPending={isPending} onPress={confirm}>
        {m.request_confirm()}
      </Button>
      <DeclineRequest request={session} when={when} onDeclined={declined} onOvertaken={fail} />
      <MoveButton desk={desk} />
      {whatsappUrl === undefined ? undefined : <WhatsAppLink url={whatsappUrl} variant="ghost" />}
    </div>
  );
}

export { RequestButtons };
