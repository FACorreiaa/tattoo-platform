import { useCallback, useState } from "react";

import type { DeclineCode } from "./decline.ts";
import type { StepId } from "./steps.ts";
import type { FormPlace } from "./useFormPlace.ts";

interface Decline {
  /** Why the studio says no, while the visitor is on the decline screen. */
  declined: DeclineCode | undefined;
  decline: (code: DeclineCode) => void;
  /** From the decline screen back to the answer. */
  changeAnswer: () => void;
  /** An answer changed: the no before it is not said again. */
  forget: () => void;
}

/** The step that holds the answer a studio said no to. */
const STEP_OF_DECLINE: Readonly<Record<DeclineCode, StepId>> = {
  declined_style: "style",
  declined_cover_up: "idea",
  declined_placement: "placement",
  declined_below_minimum: "size",
};

/**
 * The studio's no, with a place of its own in the browser's history over the step that holds the answer: back
 * leaves it.
 */
function useDecline({ mark, open, backTo }: FormPlace): Decline {
  const [code, setCode] = useState<DeclineCode>();
  const declined = mark === "declined" ? code : undefined;
  const decline = useCallback(
    (next: DeclineCode) => {
      setCode(next);
      open(STEP_OF_DECLINE[next], "declined");
    },
    [open],
  );
  const changeAnswer = useCallback(() => {
    if (declined !== undefined) {
      backTo(STEP_OF_DECLINE[declined]);
    }
  }, [backTo, declined]);
  const forget = useCallback(() => {
    setCode(undefined);
  }, []);
  return { declined, decline, changeAnswer, forget };
}

export type { Decline };
export { useDecline };
