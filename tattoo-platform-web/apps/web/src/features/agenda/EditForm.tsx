import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { PanelForm } from "./PanelForm.tsx";
import type { EditDraft, EditErrors } from "./sessionEdit.ts";
import { checkEdit, draftOfSession, editErrorsOf } from "./sessionEdit.ts";
import type { AppointmentUpdate } from "./sessionQueries.ts";
import { updateSession } from "./sessionQueries.ts";
import { useDraftForm, useSetField } from "./useDraftForm.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import { failureText } from "./useSessionDesk.ts";

interface EditFormProps {
  session: Appointment;
  desk: SessionDesk;
  onSaved: () => void;
  onLeave: () => void;
}

/** What was agreed, in place under the facts it changes. */
function EditForm({ session, desk, onSaved, onLeave }: EditFormProps): ReactElement {
  const form = useDraftForm<EditDraft, EditErrors, AppointmentUpdate, Appointment>({
    start: draftOfSession(session),
    check: (draft) => checkEdit(draft, session),
    send: (input) => updateSession(session.id, input),
    refused: editErrorsOf,
    onSaved: (saved, sent) => {
      desk.store(saved);
      onSaved();
      return sent;
    },
    onFailed: desk.recheck,
    failed: failureText,
  });
  const { draft, change, errors } = form;
  const setPrice = useSetField(change, "price");
  const setDeposit = useSetField(change, "deposit");
  const setNote = useSetField(change, "note");
  const isStarting = session.priceFrom && draft.price === draftOfSession(session).price;
  return (
    <PanelForm title={m.session_edit_title()} form={form} onLeave={onLeave}>
      <TextField
        label={m.services_price_label()}
        description={isStarting ? m.session_price_from_hint() : undefined}
        inputMode="decimal"
        autoComplete="off"
        value={draft.price}
        onChange={setPrice}
        error={errors.price}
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
