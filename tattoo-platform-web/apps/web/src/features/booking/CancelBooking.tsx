import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { CancelAnswer } from "./appointmentApi.ts";

interface CancelBookingProps {
  /** Still a request: its words say so. */
  isRequest: boolean;
  /** Sends it. What it answers says how the session stands, unless it may be tried again. */
  onCancel: () => Promise<CancelAnswer>;
}

/** The button that calls a session off, behind a question: a link opened by mistake changes nothing. */
function CancelBooking({ isRequest, onCancel }: CancelBookingProps): ReactElement {
  const flight = useSingleFlight();
  const [isPending, setIsPending] = useState(false);
  const [problem, setProblem] = useState<string>();
  const send = useCallback(() => {
    if (!flight.begin()) {
      return;
    }
    setIsPending(true);
    setProblem(undefined);
    void (async () => {
      const { kind } = await onCancel();
      flight.end();
      setIsPending(false);
      if (kind === "failed" || kind === "tooMany") {
        setProblem(kind === "tooMany" ? m.manage_cancel_too_many() : m.manage_cancel_failed());
      }
    })();
  }, [flight, onCancel]);
  const trigger = useMemo(
    () => <Button className="self-start">{isRequest ? m.manage_cancel_request() : m.manage_cancel_session()}</Button>,
    [isRequest],
  );
  return (
    <ModalDialog
      title={isRequest ? m.manage_cancel_request_title() : m.manage_cancel_session_title()}
      trigger={trigger}
      isBusy={isPending}
    >
      {(close) => (
        <div className="flex flex-col gap-6">
          <p className="text-base">{m.manage_cancel_body()}</p>
          {problem === undefined ? undefined : <ErrorNote>{problem}</ErrorNote>}
          <div className="flex flex-wrap gap-3">
            <Button variant="primary" isPending={isPending} onPress={send}>
              {m.manage_cancel_confirm()}
            </Button>
            <Button isDisabled={isPending} onPress={close}>
              {m.manage_cancel_keep()}
            </Button>
          </div>
        </div>
      )}
    </ModalDialog>
  );
}

export type { CancelBookingProps };
export { CancelBooking };
