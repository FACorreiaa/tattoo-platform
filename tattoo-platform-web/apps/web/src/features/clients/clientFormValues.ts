import type { AppLocale } from "@/features/i18n/locale.ts";
import { ENDONYMS, LOCALES } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import type { ClientDetail, ClientInput, ClientRef } from "./clientQueries.ts";
import { ApiFailureError, atHandle, failureMessage, isStudioSwitch, SOURCE_LABELS, SOURCES } from "./clientQueries.ts";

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

/** The field each `invalid_field` message names, as the server spells it. */
const SERVER_FIELDS: Readonly<Record<string, Field>> = {
  name: "name",
  email: "email",
  phone: "phone",
  instagramHandle: "instagram",
  instagram: "instagram",
  locale: "locale",
  source: "source",
  referredBy: "referredBy",
};

const FIELD_ERRORS: Readonly<Record<Field, () => string>> = {
  name: () => m.client_name_required(),
  email: () => m.client_email_invalid(),
  phone: () => m.client_phone_invalid(),
  instagram: () => m.client_instagram_invalid(),
  locale: () => m.client_locale_invalid(),
  source: () => m.client_source_invalid(),
  referredBy: () => m.client_referrer_invalid(),
};

const INVALID_FIELD_PREFIX = "invalid field: ";

/** The other refusals that belong on a field. */
const FIELD_OF_CODE: Readonly<Record<string, Field>> = {
  client_email_taken: "email",
  unknown_referrer: "referredBy",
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

/**
 * The request body: every field as typed, untouched (the server trims and normalises), and blank ones
 * left out. A phone that is still only the prefilled country code counts as blank. On an edit this is
 * a full replace, so the referrer is sent again too.
 */
function toInput(values: Values): ClientInput {
  const phone = values.phone.trim() === PHONE_PREFIX.trim() ? "" : values.phone;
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

/** A refusal that names a field (`invalid_field`, a taken email, an unknown referrer), else undefined. */
function fieldOf(error: ApiFailureError): Field | undefined {
  if (error.code === "invalid_field") {
    const detail = error.detail ?? "";
    return detail.startsWith(INVALID_FIELD_PREFIX)
      ? SERVER_FIELDS[detail.slice(INVALID_FIELD_PREFIX.length)]
      : undefined;
  }
  return error.code === undefined ? undefined : FIELD_OF_CODE[error.code];
}

/**
 * Where a refusal belongs: on the field it names, or, without one, above the buttons. A studio switched
 * in another tab gets no message here: the console's notice is the only one.
 */
function placeFailure(error: unknown): { field: Field | undefined; message: string | undefined } {
  if (isStudioSwitch(error)) {
    return { field: undefined, message: undefined };
  }
  const field = error instanceof ApiFailureError ? fieldOf(error) : undefined;
  if (field === undefined) {
    return { field, message: failureMessage(error, () => m.client_save_failed()) };
  }
  const taken = error instanceof ApiFailureError && error.code === "client_email_taken";
  return { field, message: taken ? m.client_email_taken() : FIELD_ERRORS[field]() };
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
export { fieldOptions, filled, placeFailure, startingValues, toInput };
