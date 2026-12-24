import type { ReactElement } from "react";

import type { Appointment } from "./agendaQueries.ts";
import { CancelSession } from "./CancelSession.tsx";
import { MoveButton } from "./MoveButton.tsx";
import type { SessionDesk } from "./useSessionDesk.ts";
import type { SessionWrites } from "./useSessionWrites.ts";

interface ChangeButtonsProps {
  session: Appointment;
  /** When it is, in the studio. */
  when: string;
  desk: SessionDesk;
  writes: SessionWrites;
}

/** Another time, or none. */
function ChangeButtons({ session, when, desk, writes }: ChangeButtonsProps): ReactElement {
  const { cancel, pending } = writes;
  return (
    <>
      <MoveButton desk={desk} />
      <CancelSession session={session} when={when} isPending={pending === "cancel"} onConfirm={cancel} />
    </>
  );
}

export type { ChangeButtonsProps };
export { ChangeButtons };
