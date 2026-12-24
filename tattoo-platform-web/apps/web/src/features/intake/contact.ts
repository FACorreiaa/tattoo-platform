import type { PublicIntake } from "./decline.ts";

// The API's own rules for contact details (internal/platform/contact), so that a visitor meets them while
// typing and not after sending. The API normalises what is sent: these only say whether it can.

type PhoneCountry = NonNullable<PublicIntake["phoneCountry"]>;

const PHONE_SEPARATORS = /[ \-.()]/gu;
const PHONE = /^\+[1-9]\d{6,14}$/u;
const INSTAGRAM = /^@?[a-z0-9._]{1,30}$/iu;
/** One "@", nothing blank or invisible, and a domain with a dot inside it. */
const EMAIL = /^[^\s\p{Cc}@]+@[^\s\p{Cc}@.](?:[^\s\p{Cc}@]*[^\s\p{Cc}@.])?$/u;
const MAX_EMAIL_BYTES = 254;

function bareNumber(text: string): string {
  return text.trim().replaceAll(PHONE_SEPARATORS, "");
}

/** The number as it is dialled from anywhere: one of `country` typed without its code gets it. */
function dialled(text: string, country: PhoneCountry | undefined): string {
  const typed = text.trim();
  return country !== undefined && new RegExp(country.national, "u").test(bareNumber(typed))
    ? `${country.prefix} ${typed}`
    : typed;
}

/** True for a phone number the API can store: 7 to 15 digits with the country code, or one of `country` without. */
function isPhone(text: string, country?: PhoneCountry): boolean {
  return PHONE.test(bareNumber(dialled(text, country)).replace(/^00/u, "+"));
}

/** True for an Instagram handle, with or without its `@` (`contact.NormalizeInstagram`). */
function isInstagram(text: string): boolean {
  return INSTAGRAM.test(text.trim());
}

/** True for an address the API takes (`contact.NormalizeEmail`): a sanity check, not an RFC parser. */
function isEmail(text: string): boolean {
  const email = text.trim();
  return (
    EMAIL.test(email) &&
    email.slice(email.indexOf("@")).includes(".") &&
    new TextEncoder().encode(email).length <= MAX_EMAIL_BYTES
  );
}

export type { PhoneCountry };
export { dialled, isEmail, isInstagram, isPhone };
