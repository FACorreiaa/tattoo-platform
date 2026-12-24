import { m } from "@/paraglide/messages.js";

import type { AnswerErrors, Asking, BookingAnswers } from "./bookingAnswers.ts";
import { fieldRefusal, noteRefusal, problemsOf } from "./bookingAnswers.ts";
import type { BookingVisit } from "./bookingVisit.ts";

/** What is wrong with each answer: what the last send was refused for, and what is still missing. */
function errorsOf(visit: BookingVisit, answers: BookingAnswers, asking: Asking): AnswerErrors {
  const { outcome, isChecked, isLinkGone } = visit;
  const missing = isChecked ? problemsOf(answers, asking) : {};
  if (outcome.kind !== "refused") {
    return missing;
  }
  if (outcome.code === "slot_taken") {
    // That the hour is missing is what `takenOf` says.
    return { ...missing, startsAt: undefined };
  }
  // A personal link that died says so itself, over the fields that take its place.
  return outcome.code === "contact_required" && isLinkGone ? missing : { ...missing, ...fieldRefusal(outcome.code) };
}

/** Why the time last asked for was refused. It can be taken by the visitor's own request, when the answer to it was lost. */
function takenOf({ outcome, takenStart, unansweredStart }: BookingVisit): string | undefined {
  if (outcome.kind !== "refused" || outcome.code !== "slot_taken") {
    return undefined;
  }
  return takenStart === unansweredStart ? m.book_slot_maybe_yours() : m.book_slot_taken();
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

export { errorsOf, problemOf, takenOf };
