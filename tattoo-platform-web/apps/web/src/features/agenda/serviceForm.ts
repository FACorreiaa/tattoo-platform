import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { formatCents } from "@/lib/euros.ts";
import { parseCents, typedEuros } from "@/lib/typedEuros.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { Service, ServiceInput } from "./serviceQueries.ts";
import type { Checked } from "./useDraftForm.ts";

// The API's limits (`internal/features/agenda/services.go`), checked here so that a message is on its field at once.
const MAX_NAME = 80;
const MAX_DESCRIPTION = 500;
const MAX_PRICE_CENTS = 1_000_000;
const DURATION_STEP = 15;
const MAX_DURATION = 720;
const MINUTES_PER_HOUR = 60;

/** A service as it is typed. */
interface ServiceDraft {
  name: string;
  description: string;
  price: string;
  priceFrom: boolean;
  /** Minutes, as the select's value. */
  duration: string;
  deposit: string;
  bookableOnline: boolean;
}

type ServiceErrors = Partial<Record<"name" | "description" | "price" | "duration" | "deposit", string>>;

const NEW_SERVICE: ServiceDraft = {
  name: "",
  description: "",
  price: "",
  priceFrom: false,
  duration: String(MINUTES_PER_HOUR),
  deposit: "",
  bookableOnline: false,
};

function draftOfService(service: Service): ServiceDraft {
  const { name, description, priceCents, priceFrom, durationMinutes, depositCents, bookableOnline } = service;
  return {
    name,
    description,
    price: typedEuros(priceCents),
    priceFrom,
    duration: String(durationMinutes),
    deposit: depositCents === 0 ? "" : typedEuros(depositCents),
    bookableOnline,
  };
}

function unit(value: number, name: "hour" | "minute"): string {
  return new Intl.NumberFormat(getLocale(), { style: "unit", unit: name, unitDisplay: "short" }).format(value);
}

/** Minutes in words of the page's language: "45 min", "2 h", "2 h 30 min". */
function formatDuration(minutes: number): string {
  const rest = minutes % MINUTES_PER_HOUR;
  const hours = (minutes - rest) / MINUTES_PER_HOUR;
  return [hours > 0 ? unit(hours, "hour") : "", rest > 0 ? unit(rest, "minute") : ""].filter(Boolean).join(" ");
}

/** Every duration the API takes: a quarter of an hour to twelve, by the quarter. */
function durationOptions(): { value: string; label: string }[] {
  return Array.from({ length: MAX_DURATION / DURATION_STEP }, (_unused, index) => {
    const minutes = (index + 1) * DURATION_STEP;
    return { value: String(minutes), label: formatDuration(minutes) };
  });
}

function priceOf(text: string): number | undefined {
  const cents = parseCents(text);
  return cents !== undefined && cents <= MAX_PRICE_CENTS ? cents : undefined;
}

/** The deposit in cents, 0 for a blank field; undefined for what is not an amount up to the price. */
function depositOf(text: string, price: number | undefined): number | undefined {
  const cents = text.trim() === "" ? 0 : priceOf(text);
  // Against a price that cannot be read, only the amount itself is judged.
  return cents !== undefined && cents <= (price ?? MAX_PRICE_CENTS) ? cents : undefined;
}

function priceError(): string {
  return m.rules_error_minimum({ max: formatCents(MAX_PRICE_CENTS) });
}

function checkService(draft: ServiceDraft): Checked<ServiceErrors, ServiceInput> {
  const name = draft.name.trim();
  const description = draft.description.trim();
  const priceCents = priceOf(draft.price);
  const depositCents = depositOf(draft.deposit, priceCents);
  const errors: ServiceErrors = {
    ...(name === "" || characterCount(name) > MAX_NAME ? { name: m.services_error_name() } : {}),
    ...(characterCount(description) > MAX_DESCRIPTION ? { description: m.services_error_description() } : {}),
    ...(priceCents === undefined ? { price: priceError() } : {}),
    ...(depositCents === undefined ? { deposit: m.services_error_deposit() } : {}),
  };
  if (priceCents === undefined || depositCents === undefined || Object.keys(errors).length > 0) {
    return { errors };
  }
  const { priceFrom, bookableOnline } = draft;
  const durationMinutes = Number(draft.duration);
  return { errors, input: { name, description, priceCents, priceFrom, durationMinutes, depositCents, bookableOnline } };
}

const FIELD_REFUSALS: Readonly<Record<string, () => ServiceErrors>> = {
  invalid_name: () => ({ name: m.services_error_name() }),
  invalid_description: () => ({ description: m.services_error_description() }),
  invalid_price: () => ({ price: priceError() }),
  invalid_duration: () => ({ duration: m.services_error_duration() }),
  invalid_deposit: () => ({ deposit: m.services_error_deposit() }),
};

function serviceErrorsOf(code: string | undefined): ServiceErrors | undefined {
  return FIELD_REFUSALS[code ?? ""]?.();
}

export type { ServiceDraft, ServiceErrors };
export {
  checkService,
  depositOf,
  draftOfService,
  durationOptions,
  formatDuration,
  MAX_NAME,
  NEW_SERVICE,
  priceError,
  priceOf,
  serviceErrorsOf,
};
