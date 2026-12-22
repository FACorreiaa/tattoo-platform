import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { DeclineCode, PublicIntake } from "./decline.ts";
import { submitIntake } from "./intakeApi.ts";
import type { Refusal } from "./submission.ts";
import { refusalOf, submissionOf } from "./submission.ts";
import type { IntakeDraftStore } from "./useIntakeDraft.ts";
import type { IntakeSession } from "./useIntakeSession.ts";
import type { UseReferenceUploads } from "./useReferenceUploads.ts";

/** How a submit went: sent, no such studio, a hard no, or what to change and where. */
type SendOutcome =
  | { kind: "sent"; replyDays: number | undefined }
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

/** Sends the draft once. A refused submit counts towards the hour's limit, so nothing here tries again. */
async function sendIntake(deps: SendDeps): Promise<SendOutcome> {
  const { slug, draft, session, intake, known } = deps;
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
  const answer = await submitIntake(slug, token, body);
  if (answer.ok) {
    return { kind: "sent", replyDays: answer.replyDays };
  }
  return answer.unanswered ? say(m.intake_error_failed()) : refused(answer.code, token, deps);
}

export type { SendDeps, SendOutcome };
export { sendIntake };
