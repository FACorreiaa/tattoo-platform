import { givenPhone, PHONE_PREFIX } from "@/features/clients/clientFormValues.ts";
import type { ClientRef } from "@/features/clients/clientQueries.ts";
import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";

import { MAX_NAME, NEW_SERVICE, priceError, priceOf } from "./serviceForm.ts";
import type { Service } from "./serviceQueries.ts";
import type { AppointmentInput } from "./sessionQueries.ts";
import type { TimeDraft } from "./sessionTime.ts";
import { checkTime, TIME_REFUSALS } from "./sessionTime.ts";
import { MAX_NOTE } from "./timeOffForm.ts";
import type { Checked } from "./useDraftForm.ts";

/** A new session as it is typed. */
interface BookDraft extends TimeDraft {
  /** What is typed in the client's field. */
  clientText: string;
  /** The client picked from the list. */
  client: ClientRef | undefined;
  /** The contact below is who it is for, not `client`. */
  isNewContact: boolean;
  name: string;
  phone: string;
  email: string;
  instagram: string;
  /** A service's id, or "" for other work, which needs a name. */
  service: string;
  serviceName: string;
  price: string;
  /** What `price` was filled with when the service was chosen; its price may have changed since. */
  servicePrice: number | undefined;
  /** `price` is agreed as it stands, though it is still the one that was filled in. */
  isAgreed: boolean;
  note: string;
}

type BookErrors = Partial<
  Record<Exclude<keyof BookDraft, "clientText" | "isAgreed" | "isNewContact" | "servicePrice">, string>
>;

interface BookContext {
  timeZone: string;
  services: readonly Service[];
  /** The lead it is for, instead of whoever is typed. */
  intakeId?: string | undefined;
}

function startBooking(artist: string): BookDraft {
  return {
    clientText: "",
    client: undefined,
    isNewContact: false,
    name: "",
    phone: PHONE_PREFIX,
    email: "",
    instagram: "",
    artist,
    service: "",
    serviceName: "",
    duration: NEW_SERVICE.duration,
    price: "",
    servicePrice: undefined,
    isAgreed: false,
    // oxlint-disable-next-line unicorn/no-null -- DateField's "no day"
    day: null,
    time: "",
    note: "",
  };
}

type Part<Input> = Checked<BookErrors, Input>;

function isName(name: string): boolean {
  return name !== "" && characterCount(name) <= MAX_NAME;
}

/** The contact, whose telephone, email and handle the API judges: here, only that there is one. */
function checkContact(draft: BookDraft): Part<Pick<AppointmentInput, "contact">> {
  const name = draft.name.trim();
  const [phone, email, instagram] = [givenPhone(draft.phone), draft.email.trim(), draft.instagram.trim()];
  const errors: BookErrors = {
    ...(isName(name) ? {} : { name: m.services_error_name() }),
    ...(phone === "" && email === "" && instagram === "" ? { phone: m.session_contact_required() } : {}),
  };
  const ways = {
    ...(phone === "" ? {} : { phone }),
    ...(email === "" ? {} : { email }),
    ...(instagram === "" ? {} : { instagram }),
  };
  return { errors, input: { contact: { name, ...ways } } };
}

function checkWho(
  draft: BookDraft,
  intakeId: string | undefined,
): Part<Pick<AppointmentInput, "clientId" | "contact" | "intakeId">> {
  if (intakeId !== undefined) {
    return { errors: {}, input: { intakeId } };
  }
  if (draft.isNewContact) {
    return checkContact(draft);
  }
  return draft.client === undefined
    ? { errors: { client: m.session_client_error() } }
    : { errors: {}, input: { clientId: draft.client.id } };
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

function checkBooking(
  draft: BookDraft,
  { timeZone, services, intakeId }: BookContext,
): Checked<BookErrors, AppointmentInput> {
  const who = checkWho(draft, intakeId);
  const work = checkWork(draft, services);
  const time = checkTime(draft, timeZone);
  const internalNote = draft.note.trim();
  const errors: BookErrors = {
    ...who.errors,
    ...work.errors,
    ...time.errors,
    ...(characterCount(internalNote) > MAX_NOTE ? { note: m.agenda_error_note() } : {}),
  };
  if (Object.keys(errors).length > 0 || !("when" in time)) {
    return { errors };
  }
  const note = internalNote === "" ? {} : { internalNote };
  return { errors, input: { artistId: draft.artist, ...who.input, ...work.input, ...time.when, ...note } };
}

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

export type { BookContext, BookDraft, BookErrors };
export { bookErrorsOf, checkBooking, startBooking };
