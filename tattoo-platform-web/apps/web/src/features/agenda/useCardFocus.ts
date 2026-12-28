import type { RefCallback } from "react";
import { useCallback, useLayoutEffect, useRef } from "react";

import type { ReminderQueueRead } from "./reminderQueries.ts";

/** How long a card that took another's place takes no press: the second of a quick two was meant for the other. */
const SETTLE_MS = 500;

interface CardFocus {
  /** Of what takes the focus: the card's heading, or the end's. */
  headingRef: RefCallback<HTMLElement>;
  takeFocus: () => void;
  /** Whether what is shown has been there long enough to be pressed. */
  isSettled: () => boolean;
}

/**
 * The focus follows whatever takes a card's place: `done` counts the cards handled in the queue `data`. The first
 * card leaves it alone, and can be pressed at once.
 */
function useCardFocus(data: ReminderQueueRead | undefined, done: number): CardFocus {
  // oxlint-disable-next-line unicorn/no-null -- as `useRef` types an element
  const heading = useRef<HTMLElement>(null);
  const settledAt = useRef(0);
  const drawn = useRef({ data, done });
  const headingRef = useCallback((element: HTMLElement | null) => {
    heading.current = element;
  }, []);
  const takeFocus = useCallback(() => {
    heading.current?.focus();
  }, []);
  const isSettled = useCallback(() => performance.now() >= settledAt.current, []);
  // With the card, not after it: no press may come in between.
  useLayoutEffect(() => {
    const before = drawn.current;
    drawn.current = { data, done };
    if (before.data !== undefined && (before.data !== data || before.done !== done)) {
      takeFocus();
      // From when it is drawn, not from the answer: a slow device draws it later.
      settledAt.current = performance.now() + SETTLE_MS;
    }
  }, [data, done, takeFocus]);
  return { headingRef, takeFocus, isSettled };
}

export type { CardFocus };
export { useCardFocus };
