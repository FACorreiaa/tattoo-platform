import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { CancelSession } from "./CancelSession.tsx";
import { takeFocus } from "./takeFocus.ts";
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
  const { open, left } = desk;
  const { cancel, pending } = writes;
  const move = useCallback(() => {
    open("move");
  }, [open]);
  return (
    <>
      <Button ref={left === "move" ? takeFocus : undefined} onPress={move}>
        {m.session_move()}
      </Button>
      <CancelSession name={personOf(session)} when={when} isPending={pending === "cancel"} onConfirm={cancel} />
    </>
  );
}

export type { ChangeButtonsProps };
export { ChangeButtons };
