import type { BookingAnswers } from "./bookingAnswers.ts";
import { NO_ANSWERS, problemsOf, requestOf } from "./bookingAnswers.ts";
import type { RequestAnswer } from "./bookingApi.ts";
import { requestBooking } from "./bookingApi.ts";
import type { BookingVisit } from "./bookingVisit.ts";
import { changeVisit, readVisit } from "./bookingVisit.ts";

interface Send {
  visitId: string;
  slug: string;
  serviceId: string;
  /** Who with: with one artist the visitor never chose. */
  artistId: string;
  /** The studio knows the visitor, and they have not said they are someone else. */
  isKnown: boolean;
  website: string;
}

/** What a refusal changes on the page besides its words. */
function afterRefusal(visit: BookingVisit, code: string, isKnown: boolean): Partial<BookingVisit> {
  if (code === "slot_taken") {
    const { startsAt } = visit.answers;
    return { answers: { ...visit.answers, startsAt: "" }, takenStart: startsAt, reads: visit.reads + 1 };
  }
  // The personal link died while the form was open: from here on they are asked who they are.
  return code === "contact_required" && isKnown ? { isNotKnown: true, isLinkGone: true } : {};
}

function settled(visit: BookingVisit, answer: RequestAnswer, isKnown: boolean): Partial<BookingVisit> {
  const tries = visit.tries + 1;
  if (answer.kind === "stored") {
    const { token, expiresAt } = answer;
    const sent = { token, expiresAt, email: isKnown ? "" : visit.answers.email.trim(), isKnown };
    // The contact has done its work: only the confirmation stays.
    return { tries, answers: NO_ANSWERS, outcome: { kind: "sent", sent } };
  }
  if (answer.kind === "unknown") {
    return { tries, outcome: { kind: "unknown" }, unansweredStart: visit.answers.startsAt };
  }
  const { code } = answer;
  return { tries, outcome: { kind: "refused", code }, ...afterRefusal(visit, code, isKnown) };
}

/** Sends the request once, unless something is missing or one is on its way. The page reads how it went from the visit. */
async function sendBooking({ visitId, slug, serviceId, artistId, isKnown, website }: Send): Promise<void> {
  const { outcome, answers: typed } = readVisit(visitId);
  const answers = { ...typed, artistId };
  if (outcome.kind === "sending" || outcome.kind === "sent") {
    return;
  }
  if (Object.keys(problemsOf(answers, isKnown)).length > 0) {
    changeVisit(visitId, ({ tries }) => ({ tries: tries + 1, isChecked: true, outcome: { kind: "incomplete" } }));
    return;
  }
  changeVisit(visitId, () => ({ outcome: { kind: "sending" } }));
  const answer = await requestBooking(slug, requestOf(answers, { serviceId, isKnown, website }));
  changeVisit(visitId, (visit) => settled(visit, answer, isKnown));
}

/** Changes answers; what the last send said was about the ones before. While one is on its way nothing changes. */
function answerBooking(visitId: string, patch: Partial<BookingAnswers>): void {
  changeVisit(visitId, ({ answers, outcome }) =>
    outcome.kind === "sending" ? {} : { answers: { ...answers, ...patch }, outcome: { kind: "typing" } },
  );
}

export type { Send };
export { answerBooking, sendBooking };
