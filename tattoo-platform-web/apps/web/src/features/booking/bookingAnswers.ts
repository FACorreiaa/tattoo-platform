import type { PhoneCountry } from "@/features/intake/contact.ts";
import { isEmail, isInstagram, isPhone } from "@/features/intake/contact.ts";
import { fits, lengthOf, MAX_NAME } from "@/lib/textRules.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { BookingRequest } from "./bookingApi.ts";

/** What the visitor chose and typed; "" for nothing yet. */
interface BookingAnswers {
  artistId: string;
  /** A day of the studio's calendar, `2027-01-05`. */
  day: string;
  /** One of the starts the API gave, as it gave it. */
  startsAt: string;
  name: string;
  phone: string;
  instagram: string;
  email: string;
  note: string;
}

const NO_ANSWERS: BookingAnswers = {
  artistId: "",
  day: "",
  startsAt: "",
  name: "",
  phone: "",
  instagram: "",
  email: "",
  note: "",
};

/** What is wrong with each answer, in words. */
type AnswerErrors = { readonly [Answer in keyof BookingAnswers]?: string | undefined };

/** The API's limit (`internal/features/agenda`, `maxNote`). */
const MAX_NOTE = 500;

function noteError(): string {
  return m.book_note_error({ max: String(MAX_NOTE) });
}

function when(isWrong: boolean, text: () => string): string | undefined {
  return isWrong ? text() : undefined;
}

/** The first thing missing on the way to a time: who with, the day, the hour. */
function timeErrors({ artistId, day, startsAt }: BookingAnswers): AnswerErrors {
  if (artistId === "") {
    return { artistId: m.book_error_artist() };
  }
  if (day === "") {
    return { day: m.book_error_day() };
  }
  return { startsAt: when(startsAt === "", m.book_error_time) };
}

/** Who asks. */
interface Asking {
  /** The studio knows the visitor, and they have not said they are someone else: no contact is asked for. */
  isKnown: boolean;
  /** Whose numbers need no code; undefined when every number does. */
  phoneCountry: PhoneCountry | undefined;
}

function contactErrors(
  { name, phone, instagram, email }: BookingAnswers,
  phoneCountry: PhoneCountry | undefined,
): AnswerErrors {
  const hasPhone = phone.trim() !== "";
  const hasInstagram = instagram.trim() !== "";
  const hasEmail = email.trim() !== "";
  return {
    name: when(!fits(name, MAX_NAME), m.intake_name_error),
    phone: hasPhone
      ? when(!isPhone(phone, phoneCountry), m.intake_phone_error)
      : when(!hasInstagram && !hasEmail, m.book_reach_error),
    instagram: when(hasInstagram && !isInstagram(instagram), m.intake_instagram_error),
    email: when(hasEmail && !isEmail(email), m.intake_email_error),
  };
}

/** What stands in the way of sending, by answer; empty when nothing does. The API judges again. */
function problemsOf(answers: BookingAnswers, { isKnown, phoneCountry }: Asking): AnswerErrors {
  const all = {
    ...timeErrors(answers),
    ...(isKnown ? {} : contactErrors(answers, phoneCountry)),
    note: when(lengthOf(answers.note.trim()) > MAX_NOTE, noteError),
  };
  return Object.fromEntries(Object.entries(all).filter(([, problem]) => problem !== undefined));
}

/** The API's refusals about one answer, on its field. */
const FIELD_REFUSALS: Readonly<Record<string, () => AnswerErrors>> = {
  invalid_name: () => ({ name: m.intake_name_error() }),
  invalid_phone: () => ({ phone: m.intake_phone_error() }),
  invalid_instagram: () => ({ instagram: m.intake_instagram_error() }),
  invalid_email: () => ({ email: m.intake_email_error() }),
  contact_required: () => ({ phone: m.book_reach_error() }),
  invalid_note: () => ({ note: noteError() }),
};

/** The refusals about no single answer. */
const NOTES: Readonly<Record<string, () => string>> = {
  booking_paused: () => m.book_error_paused(),
  booking_closed: () => m.book_error_closed(),
  studio_not_found: () => m.book_error_closed(),
  too_many_open_requests: () => m.book_error_open(),
  too_many_bookings: () => m.book_error_too_many(),
};

/** The refusal `code` on the answer it is about; undefined when it is about none. */
function fieldRefusal(code: string): AnswerErrors | undefined {
  return FIELD_REFUSALS[code]?.();
}

/** The refusal `code` in words, for one about no single answer. Never the API's own message. */
function noteRefusal(code: string): string {
  return (NOTES[code] ?? m.intake_error_request)();
}

const CONTACTS = ["name", "phone", "instagram", "email"] as const;

/** The answers as `requestBooking` takes them. `website` is what a program typed in the field no person sees. */
function requestOf(
  answers: BookingAnswers,
  { serviceId, isKnown, website }: { serviceId: string; isKnown: boolean; website: string },
): BookingRequest {
  const { artistId, startsAt } = answers;
  const typed = [...(isKnown ? [] : CONTACTS), "note" as const].map((field) => [field, answers[field].trim()] as const);
  return {
    serviceId,
    artistId,
    startsAt,
    asKnownClient: isKnown,
    ...Object.fromEntries(typed.filter(([, text]) => text !== "")),
    locale: getLocale(),
    ...(website === "" ? {} : { website }),
  };
}

export type { AnswerErrors, Asking, BookingAnswers };
export { fieldRefusal, NO_ANSWERS, noteRefusal, problemsOf, requestOf };
