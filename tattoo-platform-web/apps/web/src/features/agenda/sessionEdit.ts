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
  /** A starting price is agreed as it stands. */
  isAgreed: boolean;
  deposit: string;
  note: string;
}

type EditErrors = Partial<Record<Exclude<keyof EditDraft, "isAgreed">, string>>;

function draftOfSession({ priceCents, depositCents, internalNote = "" }: Appointment): EditDraft {
  return {
    price: priceCents === undefined ? "" : typedEuros(priceCents),
    isAgreed: false,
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

/** Only what is not as it was is sent. A price that is sent is an agreed one, so the same goes only when it was agreed. */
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
  const isAsItWas = price.cents === session.priceCents && !draft.isAgreed;
  const input: AppointmentUpdate = {
    ...(price.cents === undefined || isAsItWas ? {} : { priceCents: price.cents }),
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
