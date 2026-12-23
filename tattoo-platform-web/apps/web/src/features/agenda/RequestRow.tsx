import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { RequestFacts } from "./RequestFacts.tsx";
import { declineButtonId } from "./requestText.ts";
import { useConfirmRequest } from "./useConfirmRequest.ts";
import { useMinutesLeft } from "./useMinutesLeft.ts";
import type { Answers } from "./useRequestAnswers.ts";

interface RequestRowProps {
  request: Appointment;
  /** When it is for, in the studio. */
  when: string;
  /** Whose agenda it is for, where that is not plain. */
  artist: string | undefined;
  answered: Answers["answered"];
  failed: Answers["failed"];
  /** Opens the dialog that declines it. */
  onDecline: (request: Appointment) => void;
}

/** One request with its two answers, or without them once its time is up. */
function RequestRow({ request, when, artist, answered, failed, onDecline }: RequestRowProps): ReactElement {
  const minutes = useMinutesLeft(request);
  const { confirm, isPending } = useConfirmRequest(request.id, {
    onConfirmed: answered,
    onFailed: (error) => {
      failed(request, error);
    },
  });
  const decline = useCallback(() => {
    onDecline(request);
  }, [onDecline, request]);
  const name = personOf(request);
  return (
    <li className="flex flex-col gap-3 py-4">
      <RequestFacts request={request} when={when} artist={artist} minutes={minutes} />
      {minutes === 0 ? undefined : (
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
      )}
    </li>
  );
}

export { RequestRow };
