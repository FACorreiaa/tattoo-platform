import type { Appointment } from "./agendaQueries.ts";
import type { EditDraft, EditErrors } from "./sessionEdit.ts";
import { checkEdit, draftOfSession, editErrorsOf } from "./sessionEdit.ts";
import type { AppointmentUpdate } from "./sessionQueries.ts";
import { updateSession } from "./sessionQueries.ts";
import type { DraftForm } from "./useDraftForm.ts";
import { useDraftForm } from "./useDraftForm.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import { failureText } from "./useSessionDesk.ts";

interface Editing {
  /** The session as it was when the form opened. */
  session: Appointment;
  desk: SessionDesk;
  onSaved: () => void;
}

/** The price, the deposit and the note of a session as they are typed. */
function useEditForm({ session, desk, onSaved }: Editing): DraftForm<EditDraft, EditErrors, Appointment> {
  return useDraftForm<EditDraft, EditErrors, AppointmentUpdate, Appointment>({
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
}

export type { Editing };
export { useEditForm };
