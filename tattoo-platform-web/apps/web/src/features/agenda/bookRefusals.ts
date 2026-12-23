import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { BookErrors } from "./bookDraft.ts";
import { priceError } from "./serviceForm.ts";
import { TIME_REFUSALS } from "./sessionTime.ts";

const REFUSALS: Readonly<Record<string, () => BookErrors>> = {
  ...TIME_REFUSALS,
  client_not_found: () => ({ client: m.client_not_found() }),
  contact_required: () => ({ phone: m.session_contact_required() }),
  invalid_contact_name: () => ({ name: m.services_error_name() }),
  invalid_phone: () => ({ phone: m.client_phone_invalid() }),
  invalid_email: () => ({ email: m.client_email_invalid() }),
  invalid_instagram: () => ({ instagram: m.client_instagram_invalid() }),
  service_not_found: () => ({ service: m.services_not_found() }),
  service_required: () => ({ serviceName: m.services_error_name() }),
  invalid_name: () => ({ serviceName: m.services_error_name() }),
  invalid_price: () => ({ price: priceError() }),
  invalid_deposit: () => ({ price: m.session_error_price_deposit() }),
  invalid_note: () => ({ note: m.agenda_error_note() }),
};

/** The refusals that are about a field, on that field. */
function bookErrorsOf(code: string | undefined): BookErrors | undefined {
  return REFUSALS[code ?? ""]?.();
}

/** Why a booking failed, when no field is at fault and no refusal of the agenda's explains it. */
function bookFailure(error: unknown): string {
  return codeOf(error) === "invalid_transition" ? m.session_lead_archived() : m.session_book_failed();
}

export { bookErrorsOf, bookFailure };
