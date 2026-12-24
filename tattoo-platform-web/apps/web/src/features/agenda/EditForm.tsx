import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { PanelForm } from "./PanelForm.tsx";
import { PriceField } from "./PriceField.tsx";
import { priceOf } from "./serviceForm.ts";
import { useSetField } from "./useDraftForm.ts";
import type { Editing } from "./useEditForm.ts";
import { useEditForm } from "./useEditForm.ts";

interface EditFormProps extends Editing {
  onLeave: () => void;
}

/** What was agreed, in place under the facts it changes. */
function EditForm({ onLeave, ...editing }: EditFormProps): ReactElement {
  const { session } = editing;
  const form = useEditForm(editing);
  const { draft, change, errors } = form;
  const setPrice = useSetField(change, "price");
  const setAgreed = useSetField(change, "isAgreed");
  const setDeposit = useSetField(change, "deposit");
  const setNote = useSetField(change, "note");
  return (
    <PanelForm title={m.session_edit_title()} form={form} onLeave={onLeave}>
      <PriceField
        value={draft.price}
        onChange={setPrice}
        error={errors.price}
        isStarting={session.priceFrom && priceOf(draft.price) === session.priceCents}
        isAgreed={draft.isAgreed}
        onAgree={setAgreed}
      />
      <TextField
        label={m.services_deposit_label()}
        inputMode="decimal"
        autoComplete="off"
        value={draft.deposit}
        onChange={setDeposit}
        error={errors.deposit}
      />
      <TextArea
        label={m.session_note_label()}
        description={m.agenda_time_off_note_hint()}
        value={draft.note}
        onChange={setNote}
        error={errors.note}
      />
    </PanelForm>
  );
}

export { EditForm };
