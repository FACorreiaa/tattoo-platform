import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { SessionActions } from "./sessionActions.ts";
import { takeFocus } from "./takeFocus.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import type { SessionWrites } from "./useSessionWrites.ts";

interface OutcomeButtonsProps {
  actions: SessionActions;
  desk: SessionDesk;
  writes: SessionWrites;
}

/** "Feita" and "Faltou", or the other one of the two once there is an answer. */
function OutcomeButtons({ actions, desk, writes }: OutcomeButtonsProps): ReactElement {
  const { canComplete, canMiss, isCorrection } = actions;
  const { open, left } = desk;
  const { miss, pending } = writes;
  const complete = useCallback(() => {
    open("complete");
  }, [open]);
  return (
    <>
      {canComplete ? (
        <Button
          ref={left === "complete" ? takeFocus : undefined}
          variant={isCorrection ? "ghost" : "primary"}
          onPress={complete}
        >
          {isCorrection ? m.session_fix_completed() : m.agenda_status_completed()}
        </Button>
      ) : undefined}
      {canMiss ? (
        <Button isPending={pending === "miss"} onPress={miss}>
          {isCorrection ? m.session_fix_no_show() : m.agenda_status_no_show()}
        </Button>
      ) : undefined}
    </>
  );
}

export { OutcomeButtons };
