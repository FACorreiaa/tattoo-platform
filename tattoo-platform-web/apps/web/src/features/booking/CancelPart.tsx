import type { ReactElement } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { useChunk } from "@/lib/useChunk.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { CancelBooking, CancelBookingProps } from "./CancelBooking.tsx";

async function loadCancelBooking(): Promise<typeof CancelBooking> {
  const module = await import("./CancelBooking.tsx");
  return module.CancelBooking;
}

/**
 * The way to call the session off, in its own chunk: only for a session that can still be cancelled, and after how it
 * stands is on the screen. If it does not load, that stays, and this says so and asks for it again.
 */
function CancelPart({ isRequest, onCancel }: CancelBookingProps): ReactElement | undefined {
  const [load, setLoad] = useState(() => loadCancelBooking);
  const { Part, hasFailed = false } = useChunk(load);
  const hasPressed = load !== loadCancelBooking;
  const root = useRef<HTMLDivElement>(null);
  const press = useCallback(() => {
    // Another function, for another try.
    setLoad(() => () => loadCancelBooking());
  }, []);
  // From the button that was pressed to the one that took its place.
  useEffect(() => {
    if (hasPressed && Part !== undefined) {
      root.current?.querySelector("button")?.focus();
    }
  }, [hasPressed, Part]);
  if (Part !== undefined) {
    return (
      <div ref={root}>
        <Part isRequest={isRequest} onCancel={onCancel} />
      </div>
    );
  }
  return hasFailed || hasPressed ? (
    <div className="flex flex-col items-start gap-4">
      {hasFailed ? <ErrorNote>{m.manage_cancel_missing()}</ErrorNote> : undefined}
      <Button isPending={!hasFailed} onPress={press}>
        {m.common_retry()}
      </Button>
    </div>
  ) : undefined;
}

export { CancelPart };
