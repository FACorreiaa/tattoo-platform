import { m } from "@/paraglide/messages.js";

import type { AnswerErrors, BookingAnswers } from "./bookingAnswers.ts";
import { fieldRefusal, noteRefusal, problemsOf } from "./bookingAnswers.ts";
import type { BookingVisit } from "./bookingVisit.ts";

/** What is wrong with each answer: what the last send was refused for, and what is still missing. */
function errorsOf(visit: BookingVisit, answers: BookingAnswers, isKnown: boolean): AnswerErrors {
  const { outcome, isChecked, isLinkGone, takenStart, unansweredStart } = visit;
  const missing = isChecked ? problemsOf(answers, isKnown) : {};
  if (outcome.kind !== "refused") {
    return missing;
  }
  if (outcome.code === "slot_taken") {
    // The time can be taken by the visitor's own request, when the answer to it was lost.
    const isMaybeTheirs = takenStart === unansweredStart;
    return { ...missing, startsAt: isMaybeTheirs ? m.book_slot_maybe_yours() : m.book_slot_taken() };
  }
  // A personal link that died says so itself, over the fields that take its place.
  return outcome.code === "contact_required" && isLinkGone ? missing : { ...missing, ...fieldRefusal(outcome.code) };
}

/** Why the last send did not go through, when that is about no single answer. */
function problemOf({ outcome, unansweredStart }: BookingVisit): string | undefined {
  if (outcome.kind === "unknown") {
    return m.book_error_unknown();
  }
  if (outcome.kind !== "refused" || outcome.code === "slot_taken" || fieldRefusal(outcome.code) !== undefined) {
    return undefined;
  }
  return outcome.code === "too_many_open_requests" && unansweredStart !== ""
    ? m.book_error_open_maybe_yours()
    : noteRefusal(outcome.code);
}

export { errorsOf, problemOf };
