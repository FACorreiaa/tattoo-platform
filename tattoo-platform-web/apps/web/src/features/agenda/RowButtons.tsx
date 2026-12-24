import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { declineButtonId } from "./requestText.ts";
import type { Confirming } from "./useConfirmRequest.ts";
import { useConfirmRequest } from "./useConfirmRequest.ts";
import type { Answers } from "./useRequestAnswers.ts";

interface RowButtonsProps extends Pick<Answers, "answered" | "failed">, Pick<Confirming, "fateOf" | "zone"> {
  request: Appointment;
  /** Opens the dialog that declines it. */
  onDecline: (request: Appointment) => void;
}

/** The two answers to a request in the list, each named after whoever asks. */
function RowButtons({ request, zone, fateOf, answered, failed, onDecline }: RowButtonsProps): ReactElement {
  const { confirm, isPending } = useConfirmRequest(request.id, {
    zone,
    fateOf,
    onConfirmed: answered,
    onOver: (fate) => {
      answered(request, fate);
    },
    onFailed: (error) => {
      failed(request, error);
    },
  });
  const decline = useCallback(() => {
    onDecline(request);
  }, [onDecline, request]);
  const name = personOf(request);
  return (
    <div className="flex flex-wrap gap-3">
      <Button aria-label={m.request_confirm_named({ name })} isPending={isPending} onPress={confirm}>
        {m.request_confirm()}
      </Button>
      <Button
        id={declineButtonId(request.id)}
        aria-label={m.request_decline_named({ name })}
        isDisabled={isPending}
        onPress={decline}
      >
        {m.request_decline()}
      </Button>
    </div>
  );
}

export type { RowButtonsProps };
export { RowButtons };
