import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { typedEuros } from "@/lib/typedEuros.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { depositOf, priceError, priceOf } from "./serviceForm.ts";
import type { AppointmentUpdate } from "./sessionQueries.ts";
import { MAX_NOTE } from "./timeOffForm.ts";
import type { Checked } from "./useDraftForm.ts";

/** What was agreed about a session, as it is typed. */
interface EditDraft {
  price: string;
  deposit: string;
  note: string;
}

type EditErrors = Partial<EditDraft>;

function draftOfSession({ priceCents, depositCents, internalNote = "" }: Appointment): EditDraft {
  return {
    price: priceCents === undefined ? "" : typedEuros(priceCents),
    deposit: depositCents === 0 ? "" : typedEuros(depositCents),
    note: internalNote,
  };
}

/** Blank is no price yet, unless there is one: the API cannot take it back. */
function checkPrice(text: string, current: number | undefined): { error?: string; cents?: number } {
  if (text.trim() === "") {
    return current === undefined ? {} : { error: m.session_error_price_needed() };
  }
  const cents = priceOf(text);
  return cents === undefined ? { error: priceError() } : { cents };
}

/** Only what is not as it was is sent: a price that is sent is an agreed one, even the same. */
function checkEdit(draft: EditDraft, session: Appointment): Checked<EditErrors, AppointmentUpdate> {
  const price = checkPrice(draft.price, session.priceCents);
  const depositCents = depositOf(draft.deposit, price.cents);
  const internalNote = draft.note.trim();
  const errors: EditErrors = {
    ...(price.error === undefined ? {} : { price: price.error }),
    ...(depositCents === undefined ? { deposit: m.services_error_deposit() } : {}),
    ...(characterCount(internalNote) > MAX_NOTE ? { note: m.agenda_error_note() } : {}),
  };
  if (depositCents === undefined || Object.keys(errors).length > 0) {
    return { errors };
  }
  const input: AppointmentUpdate = {
    ...(price.cents === undefined || price.cents === session.priceCents ? {} : { priceCents: price.cents }),
    ...(depositCents === session.depositCents ? {} : { depositCents }),
    ...(internalNote === (session.internalNote ?? "") ? {} : { internalNote }),
  };
  return { errors, input };
}

const REFUSALS: Readonly<Record<string, () => EditErrors>> = {
  invalid_price: () => ({ price: priceError() }),
  invalid_deposit: () => ({ deposit: m.services_error_deposit() }),
  invalid_note: () => ({ note: m.agenda_error_note() }),
};

function editErrorsOf(code: string | undefined): EditErrors | undefined {
  return REFUSALS[code ?? ""]?.();
}

export type { EditDraft, EditErrors };
export { checkEdit, draftOfSession, editErrorsOf };
