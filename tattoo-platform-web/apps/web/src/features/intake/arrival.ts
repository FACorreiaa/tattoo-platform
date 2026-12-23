import type { IntakeDraft } from "./draftStorage.ts";
import { FAILED } from "./intakeApi.ts";

/** The API's word for a session that is over: past its end, or gone with the lead it stored. */
const SESSION_OVER = "intake_session_invalid";
/**
 * The answers to a submit that say nothing about an earlier one: those given before its session is looked at (the
 * hour's limit, no such studio), a server error of the API's, and a refusal by a proxy. A proxy's server error is
 * no answer at all (`submitIntake`).
 */
const SAYS_NOTHING: ReadonlySet<string> = new Set(["too_many_intakes", "studio_not_found", FAILED]);

/** A day: more than a phone's clock is slow by. */
const CLOCK_MARGIN_MS = 86_400_000;

/**
 * Whether the API's `code`, to a request with `token`, says that the submit nobody answered had arrived. The
 * API ends a session as it stores its lead, so one that is gone well before its time was submitted; one about
 * to end by the phone's clock may have ended, and its request is not taken as received. For the submit, which passes the draft from before it left its own mark, and the uploads alike.
 */
function hasArrived(code: string | undefined, token: string, draft: IntakeDraft): boolean {
  const { unanswered, expiresAt } = draft;
  const isMarked = unanswered === true && draft.token === token;
  const hasTimeLeft = expiresAt !== undefined && Date.parse(expiresAt) - Date.now() > CLOCK_MARGIN_MS;
  return code === SESSION_OVER && isMarked && hasTimeLeft;
}

/** The mark an unanswered submit left, once a later one was answered with `code`. */
function markAfter(code: string, { unanswered }: IntakeDraft): boolean | undefined {
  return SAYS_NOTHING.has(code) ? unanswered : undefined;
}

export { hasArrived, markAfter, SESSION_OVER };
