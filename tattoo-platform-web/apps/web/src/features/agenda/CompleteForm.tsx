import type { ReactElement } from "react";

import { formatCents } from "@/lib/euros.ts";
import { parseCents, typedEuros } from "@/lib/typedEuros.ts";
import { m } from "@/paraglide/messages.js";
import { TextField } from "@/ui/TextField.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { PanelForm } from "./PanelForm.tsx";
import { saveOutcome } from "./sessionQueries.ts";
import { useDraftForm, useSetField } from "./useDraftForm.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import { failureText } from "./useSessionDesk.ts";

interface PaidDraft {
  paid: string;
}

type PaidErrors = Partial<PaidDraft>;

function paidError(): PaidErrors {
  return { paid: m.session_error_paid() };
}

/** "Feita": what was paid, which goes to the client's record. It starts at the price, and nothing is an answer. */
function CompleteForm({ session, desk }: { session: Appointment; desk: SessionDesk }): ReactElement {
  const { id, priceCents } = session;
  const { leave } = desk;
  const form = useDraftForm<PaidDraft, PaidErrors, number, Appointment>({
    start: { paid: priceCents === undefined ? "" : typedEuros(priceCents) },
    check: ({ paid }) => {
      const cents = parseCents(paid);
      return cents === undefined ? { errors: paidError() } : { errors: {}, input: cents };
    },
    send: (valueCents) => saveOutcome(id, { outcome: "completed", valueCents }),
    refused: (code) => (code === "invalid_value" ? paidError() : undefined),
    onSaved: (saved, sent) => {
      desk.store(saved);
      const amount = formatCents(parseCents(sent.paid) ?? 0);
      desk.finish({ text: m.session_completed({ amount }) });
      return sent;
    },
    onFailed: desk.recheck,
    failed: failureText,
  });
  const setPaid = useSetField(form.change, "paid");
  return (
    <PanelForm title={m.session_complete_title()} form={form} variant="primary" onLeave={leave}>
      <TextField
        label={m.session_paid_label()}
        description={m.session_paid_hint()}
        inputMode="decimal"
        autoComplete="off"
        value={form.draft.paid}
        onChange={setPaid}
        error={form.errors.paid}
      />
    </PanelForm>
  );
}

export { CompleteForm };
