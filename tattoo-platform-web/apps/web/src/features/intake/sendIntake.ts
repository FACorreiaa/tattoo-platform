import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import { hasArrived, markAfter, SESSION_OVER } from "./arrival.ts";
import type { DeclineCode, PublicIntake } from "./decline.ts";
import { draftOnPage, nextForm } from "./formOnPage.ts";
import type { SubmitIntake } from "./intakeApi.ts";
import { submitIntake } from "./intakeApi.ts";
import type { Refusal } from "./submission.ts";
import { refusalOf, submissionOf } from "./submission.ts";
import type { IntakeDraftStore } from "./useIntakeDraft.ts";
import type { IntakeSession } from "./useIntakeSession.ts";
import type { UseReferenceUploads } from "./useReferenceUploads.ts";

/**
 * How a submit went: sent (`already`, by an earlier submit whose answer was lost), no such studio, a hard no,
 * or what to change and where.
 */
type SendOutcome =
  | { kind: "sent"; already: boolean; replyDays: number | undefined }
  | { kind: "gone" }
  | { kind: "declined"; code: DeclineCode }
  | { kind: "refused"; refusal: Refusal };

interface SendDeps {
  /** The form's visit (`useFormPlace`), which finds the form on the page once the API answers. */
  visit: string;
  slug: string;
  draft: IntakeDraftStore;
  session: IntakeSession;
  uploads: UseReferenceUploads;
  intake: PublicIntake;
  /** The lead goes to the client of the visitor's personal link. */
  known: boolean;
  /** Asks for the studio's rules again, after the API judged by others than the page's. */
  refreshRules: () => Promise<PublicIntake | undefined>;
}

/** The hard no's shown as a page of their own; a budget under the minimum is answered on its field. */
const DECLINES: readonly DeclineCode[] = ["declined_style", "declined_placement", "declined_cover_up"];
const ABOUT_RULES: ReadonlySet<string> = new Set([
  ...DECLINES,
  "invalid_style",
  "declined_below_minimum",
  "minimum_not_acknowledged",
]);

/** Why the images hold the submit back, while they do. */
function heldBackBy({ items }: UseReferenceUploads): string | undefined {
  if (items.some(({ state }) => state === "uploading")) {
    return m.intake_refs_wait();
  }
  return items.some(({ state }) => state === "failed") ? m.intake_refs_failed() : undefined;
}

function say(note: string): SendOutcome {
  return { kind: "refused", refusal: { screen: "summary", errors: {}, note } };
}

/** The session is over: its images went with it. Never sent again by itself, least of all without them. */
function sessionOver(token: string, { draft, session, uploads }: SendDeps, why: string): SendOutcome {
  const hadImages = draft.current().references.length > 0;
  session.renew(token);
  if (!hadImages) {
    return say(m.intake_error_session());
  }
  uploads.startOver(why);
  return { kind: "refused", refusal: { screen: "idea", errors: {} } };
}

/** What the API's `code` means for the form, once the draft and the rules are up to date with it. */
async function refused(code: string, token: string, deps: SendDeps): Promise<SendOutcome> {
  if (code === SESSION_OVER) {
    return sessionOver(token, deps, m.intake_refs_lost());
  }
  if (code === "reference_not_found") {
    return sessionOver(token, deps, m.intake_refs_missing());
  }
  if (code === "studio_not_found") {
    return { kind: "gone" };
  }
  if (code === "contact_required" && deps.known) {
    // The personal link names no one any more: the visitor gives a contact like anybody else.
    deps.draft.update({ notKnown: true });
    return { kind: "refused", refusal: { screen: "contact", errors: {}, note: m.intake_known_gone() } };
  }
  const { minSessionCents, styles } = (ABOUT_RULES.has(code) ? await deps.refreshRules() : undefined) ?? deps.intake;
  if (code === "invalid_style" && styles.length === 0) {
    // There is no step left to say it on, and nothing to change: the next request goes without one.
    return say(m.intake_style_gone_send());
  }
  const declined = DECLINES.find((decline) => decline === code);
  return declined === undefined
    ? { kind: "refused", refusal: refusalOf(code, minSessionCents) }
    : { kind: "declined", code: declined };
}

/**
 * Marks the draft of the session `token` as the API's answer leaves it. At once, whether or not there is a form on
 * the page: the visitor may have left, and the browser must not go on saying that nobody answered.
 */
function mark(token: string, unanswered: boolean | undefined, deps: SendDeps): void {
  const draft = draftOnPage(deps.visit, deps.draft);
  if (draft.current().token === token) {
    draft.update({ unanswered });
  }
}

/** One submit of `body`, and what its answer, or the lack of one, means to the form on the page by then. */
async function deliver(token: string, body: SubmitIntake, deps: SendDeps): Promise<SendOutcome> {
  const { visit, slug, intake } = deps;
  const draft = draftOnPage(visit, deps.draft);
  const before = draft.current();
  // Marked before it leaves: a visitor who reloads while it is on its way gets no answer either.
  draft.update({ unanswered: true });
  const answer = await submitIntake(slug, token, body);
  if (answer.ok) {
    return { kind: "sent", already: false, replyDays: answer.replyDays };
  }
  if (answer.unanswered) {
    await nextForm(visit);
    return say(m.intake_error_failed());
  }
  if (hasArrived(answer.code, token, before)) {
    return { kind: "sent", already: true, replyDays: intake.replyDays };
  }
  mark(token, markAfter(answer.code, before), deps);
  const { deps: shown } = await nextForm(visit);
  return refused(answer.code, token, shown);
}

/** Sends `answers`, the draft as it was at "Enviar", once. A refused submit counts towards the hour's limit, so nothing here tries again. */
async function sendIntake(answers: IntakeDraftStore["draft"], deps: SendDeps): Promise<SendOutcome> {
  const { visit, session, intake, known } = deps;
  let token = "";
  try {
    token = await session.ensure();
  } catch (error) {
    await nextForm(visit);
    return say(codeOf(error) === "too_many_sessions" ? m.intake_error_too_many() : m.public_poll_failed_body());
  }
  const body = submissionOf(answers, {
    references: answers.references,
    known,
    styles: intake.styles,
    minSessionCents: intake.minSessionCents,
  });
  if (body === undefined) {
    return say(m.intake_error_request());
  }
  return deliver(token, body, deps);
}

export type { SendDeps, SendOutcome };
export { heldBackBy, sendIntake };
