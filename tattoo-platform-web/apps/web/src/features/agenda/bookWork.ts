import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { BookDraft, BookErrors } from "./bookDraft.ts";
import { MAX_NAME, priceError, priceOf } from "./serviceForm.ts";
import type { Service } from "./serviceQueries.ts";
import type { AppointmentInput } from "./sessionQueries.ts";
import type { Checked } from "./useDraftForm.ts";

/** What some of the fields come to. */
type Part<Input> = Checked<BookErrors, Input>;

function isName(name: string): boolean {
  return name !== "" && characterCount(name) <= MAX_NAME;
}

/**
 * The price as an agreed one: left out while it is the one the service filled in and nobody said it is agreed, or
 * blank without a service.
 */
function checkPrice(draft: BookDraft, service: Service | undefined): Part<Pick<AppointmentInput, "priceCents">> {
  if (service === undefined && draft.price.trim() === "") {
    return { errors: {}, input: {} };
  }
  const priceCents = priceOf(draft.price);
  if (priceCents === undefined) {
    return { errors: { price: priceError() } };
  }
  if (priceCents === draft.servicePrice && !draft.isAgreed) {
    return { errors: {}, input: {} };
  }
  if (priceCents < (service?.depositCents ?? 0)) {
    return { errors: { price: m.session_error_price_deposit() } };
  }
  return { errors: {}, input: { priceCents } };
}

/** What the session is, and its price. */
function checkWork(
  draft: BookDraft,
  services: readonly Service[],
): Part<Pick<AppointmentInput, "priceCents" | "serviceId" | "serviceName">> {
  const service = services.find(({ id }) => id === draft.service);
  if (draft.service !== "" && service === undefined) {
    return { errors: { service: m.services_not_found() } };
  }
  const serviceName = draft.serviceName.trim();
  const price = checkPrice(draft, service);
  const isNamed = service !== undefined || isName(serviceName);
  return {
    errors: { ...(isNamed ? {} : { serviceName: m.services_error_name() }), ...price.errors },
    input: { ...(service === undefined ? { serviceName } : { serviceId: service.id }), ...price.input },
  };
}

export type { Part };
export { checkWork, isName };
