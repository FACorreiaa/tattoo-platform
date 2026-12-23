import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { declinedNote } from "./answerNotes.ts";
import type { BookingDecline } from "./requestQueries.ts";
import { declineRequest } from "./requestQueries.ts";
import { isSessionGone } from "./sessionQueries.ts";
import type { Checked, DraftForm } from "./useDraftForm.ts";
import { useDraftForm } from "./useDraftForm.ts";
import type { Note } from "./useSaid.ts";

/** The API's limit (`internal/features/agenda/requests.go`). */
const MAX_MESSAGE = 500;

interface Declining {
  request: Appointment;
  /** The request as it is now, and what to say of it. */
  onDeclined: (declined: Appointment, note: Note) => void;
  /** It no longer waits for an answer, or is not there. */
  onOvertaken: (error: Error) => void;
  /** Closes the dialog, declined or too late. */
  close: () => void;
}

interface DeclineDraft {
  message: string;
}

type DeclineErrors = Partial<DeclineDraft>;

function tooLong(): DeclineErrors {
  return { message: m.request_decline_message_error() };
}

function checkDecline({ message }: DeclineDraft): Checked<DeclineErrors, BookingDecline> {
  const words = message.trim();
  if (characterCount(words) > MAX_MESSAGE) {
    return { errors: tooLong() };
  }
  return { errors: {}, input: words === "" ? {} : { message: words } };
}

/** The message that goes with a no. What is typed stays when it fails. */
function useDeclineForm({
  request,
  onDeclined,
  onOvertaken,
  close,
}: Declining): DraftForm<DeclineDraft, DeclineErrors, Appointment> {
  return useDraftForm<DeclineDraft, DeclineErrors, BookingDecline, Appointment>({
    start: { message: "" },
    check: checkDecline,
    send: (input) => declineRequest(request.id, input),
    refused: (code) => (code === "invalid_message" ? tooLong() : undefined),
    onSaved: (declined, sent) => {
      close();
      onDeclined(declined, declinedNote(declined));
      return sent;
    },
    onFailed: (error) => {
      if (codeOf(error) === "invalid_transition" || isSessionGone(error)) {
        close();
        onOvertaken(error);
      }
    },
    failed: () => m.request_answer_failed(),
  });
}

export type { Declining };
export { useDeclineForm };
