import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { DeclineCode, PublicIntake } from "./decline.ts";
import type { IntakeDraft } from "./draftStorage.ts";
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
const ABOUT_RULES: ReadonlySet<string> = new Set([...DECLINES, "declined_below_minimum", "minimum_not_acknowledged"]);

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

/**
 * Whether the submit before, with this token, arrived though nobody said so. The API ends a session as it
 * stores its lead, so one that is gone before its time was submitted.
 */
function hasArrived({ unanswered, expiresAt }: IntakeDraft): boolean {
  return unanswered === true && expiresAt !== undefined && Date.now() < Date.parse(expiresAt);
}

/** What the API's `code` means for the form, once the draft and the rules are up to date with it. */
async function refused(code: string, token: string, deps: SendDeps): Promise<SendOutcome> {
  if (code === "intake_session_invalid") {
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
  const { minSessionCents } = (ABOUT_RULES.has(code) ? await deps.refreshRules() : undefined) ?? deps.intake;
  const declined = DECLINES.find((decline) => decline === code);
  return declined === undefined
    ? { kind: "refused", refusal: refusalOf(code, minSessionCents) }
    : { kind: "declined", code: declined };
}

/** One submit of `body`, and what its answer, or the lack of one, means. */
async function deliver(token: string, body: SubmitIntake, deps: SendDeps): Promise<SendOutcome> {
  const { slug, draft, intake } = deps;
  const before = draft.current();
  // Marked before it leaves: a visitor who reloads while it is on its way gets no answer either.
  draft.update({ unanswered: true });
  const answer = await submitIntake(slug, token, body);
  if (answer.ok) {
    return { kind: "sent", already: false, replyDays: answer.replyDays };
  }
  if (answer.unanswered) {
    return say(m.intake_error_failed());
  }
  if (answer.code === "intake_session_invalid" && hasArrived(before)) {
    return { kind: "sent", already: true, replyDays: intake.replyDays };
  }
  draft.update({ unanswered: undefined });
  return refused(answer.code, token, deps);
}

/** Sends the draft once. A refused submit counts towards the hour's limit, so nothing here tries again. */
async function sendIntake(deps: SendDeps): Promise<SendOutcome> {
  const { draft, session, intake, known } = deps;
  let token = "";
  try {
    token = await session.ensure();
  } catch (error) {
    return say(codeOf(error) === "too_many_sessions" ? m.intake_error_too_many() : m.public_poll_failed_body());
  }
  const answers = draft.current();
  const body = submissionOf(answers, {
    references: answers.references,
    known,
    minSessionCents: intake.minSessionCents,
  });
  if (body === undefined) {
    return say(m.intake_error_request());
  }
  return deliver(token, body, deps);
}

export type { SendDeps, SendOutcome };
export { sendIntake };
