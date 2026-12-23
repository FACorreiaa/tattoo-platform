import type { AppLocale } from "@/features/i18n/locale.ts";
import { ENDONYMS, LOCALES } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import type { ClientDetail, ClientInput, ClientRef } from "./clientQueries.ts";
import { atHandle, codeOf, failureMessage, isStudioSwitch, SOURCE_LABELS, SOURCES } from "./clientQueries.ts";

/** Most clients are Portuguese numbers; the country code is there to keep, or to change. */
const PHONE_PREFIX = "+351 ";

type TextFieldName = "name" | "email" | "phone" | "instagram";
type Field = TextFieldName | "locale" | "source" | "referredBy";

interface Values {
  name: string;
  email: string;
  phone: string;
  instagram: string;
  locale: string;
  source: string;
  referrer: ClientRef | undefined;
}

type ValueName = Exclude<keyof Values, "referrer">;
type Errors = Partial<Record<Field, string | undefined>>;

/** Each refusal that belongs on a field, by its `code`: the field, and what to say there. */
const FIELD_ERRORS: Readonly<Record<string, { field: Field; message: () => string }>> = {
  invalid_name: { field: "name", message: () => m.client_name_invalid() },
  invalid_email: { field: "email", message: () => m.client_email_invalid() },
  invalid_phone: { field: "phone", message: () => m.client_phone_invalid() },
  invalid_instagram: { field: "instagram", message: () => m.client_instagram_invalid() },
  invalid_locale: { field: "locale", message: () => m.client_locale_invalid() },
  invalid_source: { field: "source", message: () => m.client_source_invalid() },
  invalid_referrer: { field: "referredBy", message: () => m.client_referrer_invalid() },
  unknown_referrer: { field: "referredBy", message: () => m.client_referrer_invalid() },
  client_email_taken: { field: "email", message: () => m.client_email_taken() },
};

/** A new client starts blank with the phone's country code; an edit starts from what is stored, the handle with its @. */
function startingValues(client: ClientDetail | undefined): Values {
  return {
    name: client?.name ?? "",
    email: client?.email ?? "",
    phone: client?.phone ?? PHONE_PREFIX,
    instagram: client?.instagramHandle === undefined ? "" : atHandle(client.instagramHandle),
    locale: client?.locale ?? "",
    source: client?.source ?? "",
    referrer: client?.referredBy,
  };
}

function filled(value: string): boolean {
  return value.trim() !== "";
}

/** The phone as typed, or "" while it is only the country code it starts with. */
function givenPhone(phone: string): string {
  return phone.trim() === PHONE_PREFIX.trim() ? "" : phone.trim();
}

/**
 * The request body: every field as typed, untouched (the server trims and normalises), and blank ones
 * left out. A phone that is still only the prefilled country code counts as blank. On an edit this is
 * a full replace, so the referrer is sent again too.
 */
function toInput(values: Values): ClientInput {
  const phone = givenPhone(values.phone);
  return {
    name: values.name,
    ...(filled(values.email) ? { email: values.email } : {}),
    ...(filled(phone) ? { phone } : {}),
    ...(filled(values.instagram) ? { instagramHandle: values.instagram } : {}),
    ...(filled(values.locale) ? { locale: values.locale } : {}),
    ...(filled(values.source) ? { source: values.source } : {}),
    ...(values.referrer === undefined ? {} : { referredBy: values.referrer.id }),
  };
}

/**
 * Where a refusal belongs, read from its `code` alone: on the field it names, or, without one, above the
 * buttons. A studio switched in another tab gets no message here: the console's notice is the only one.
 */
function placeFailure(error: unknown): { field: Field | undefined; message: string | undefined } {
  if (isStudioSwitch(error)) {
    return { field: undefined, message: undefined };
  }
  const code = codeOf(error);
  const onField = code === undefined ? undefined : FIELD_ERRORS[code];
  if (onField === undefined) {
    return { field: undefined, message: failureMessage(error, () => m.client_save_failed()) };
  }
  return { field: onField.field, message: onField.message() };
}

interface Option {
  value: string;
  label: string;
}

/** The locale and source pickers' options, each led by "not set". Languages name themselves. */
function fieldOptions(): { locales: Option[]; sources: Option[] } {
  const unset = { value: "", label: m.client_unset() };
  return {
    locales: [unset, ...LOCALES.map((locale: AppLocale) => ({ value: locale, label: ENDONYMS[locale] }))],
    sources: [unset, ...SOURCES.map((source) => ({ value: source, label: SOURCE_LABELS[source]() }))],
  };
}

export type { Errors, Field, TextFieldName, ValueName, Values };
export { fieldOptions, filled, givenPhone, PHONE_PREFIX, placeFailure, startingValues, toInput };
