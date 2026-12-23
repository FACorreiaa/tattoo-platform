import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { updateSession } from "./sessionQueries.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import { failureText } from "./useSessionDesk.ts";

/** "Sinal pago": saved as it is pressed, and back as it was when that fails. */
function DepositPaid({ session, desk }: { session: Appointment; desk: SessionDesk }): ReactElement {
  const { id, depositPaid } = session;
  const { mutate, isPending, variables, error } = useMutation({
    // In order: two quick presses end as the last one says.
    scope: { id: `deposit-${id}` },
    mutationFn: (isPaid: boolean) => updateSession(id, { depositPaid: isPaid }),
    onSuccess: desk.store,
    onError: desk.recheck,
  });
  useRecheckWhenLost(error);
  const change = useCallback(
    (isPaid: boolean) => {
      mutate(isPaid);
    },
    [mutate],
  );
  return (
    <div className="flex flex-col">
      <Checkbox
        label={m.session_deposit_paid()}
        isSelected={isPending ? variables : depositPaid}
        onChange={change}
        error={error === null || isStudioSwitch(error) ? undefined : failureText(error)}
      />
    </div>
  );
}

export { DepositPaid };
