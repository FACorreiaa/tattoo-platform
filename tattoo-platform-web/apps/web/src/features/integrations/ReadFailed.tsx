import type { ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import { isRefusal } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { isConnectionOver } from "./calendarQueries.ts";
import { cardHeading } from "./cardId.ts";

interface ReadFailedProps {
  error: unknown;
  /** The same, in words. */
  why: string;
  /** Asks again. */
  ask: () => Promise<{ isSuccess: boolean }>;
  /** The card's heading, when it is not the calendar's. */
  headingId?: string | undefined;
}

/** The API would say the same again, unless what it refused is what was asked about, and may have changed. */
function isFinal(error: unknown): boolean {
  return isRefusal(error) && !isConnectionOver(error);
}

/**
 * Why a part of the card could not be read, and "Tentar outra vez". Both stay while it is asked for again, with the
 * button pending. An answer takes the button away, so the card's heading gets the focus, unless the artist has gone
 * to something else by then. Another failure is announced as the first one was.
 */
function ReadFailed({ error, why, ask, headingId }: ReadFailedProps): ReactElement {
  const [round, setRound] = useState(0);
  const [isAsking, setIsAsking] = useState(false);
  const place = useRef<HTMLDivElement>(null);
  const retry = useCallback(() => {
    const again = async (): Promise<void> => {
      setIsAsking(true);
      const { isSuccess } = await ask();
      setIsAsking(false);
      setRound((now) => now + 1);
      const at = document.activeElement;
      if (isSuccess && (at === null || at === document.body || place.current?.contains(at) === true)) {
        cardHeading(headingId)?.focus();
      }
    };
    void again();
  }, [ask, headingId]);
  return (
    <div ref={place} className="flex flex-col items-start gap-4">
      <ErrorNote key={round}>{why}</ErrorNote>
      {isFinal(error) ? undefined : (
        <Button isPending={isAsking} onPress={retry}>
          {m.common_retry()}
        </Button>
      )}
    </div>
  );
}

export { ReadFailed };
