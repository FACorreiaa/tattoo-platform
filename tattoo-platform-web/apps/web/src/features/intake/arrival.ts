import type { IntakeDraft } from "./draftStorage.ts";
import { FAILED } from "./intakeApi.ts";

/** The API's word for a session that is over: past its end, or gone with the lead it stored. */
const SESSION_OVER = "intake_session_invalid";
/**
 * The answers to a submit given before its session is looked at: the hour's limit, no such studio, and any
 * answer that is not the API's own word (a server error, a proxy). They say nothing about an earlier submit.
 */
const SAYS_NOTHING: ReadonlySet<string> = new Set(["too_many_intakes", "studio_not_found", FAILED]);

/**
 * Whether the API's `code`, to a request with `token`, says that the submit nobody answered had arrived. The
 * API ends a session as it stores its lead, so one that is gone before its time was submitted. For the
 * submit, which passes the draft from before it left its own mark, and the uploads alike.
 */
function hasArrived(code: string | undefined, token: string, draft: IntakeDraft): boolean {
  const { unanswered, expiresAt } = draft;
  const isMarked = unanswered === true && draft.token === token;
  return code === SESSION_OVER && isMarked && expiresAt !== undefined && Date.now() < Date.parse(expiresAt);
}

/** The mark an unanswered submit left, once a later one was answered with `code`. */
function markAfter(code: string, { unanswered }: IntakeDraft): boolean | undefined {
  return SAYS_NOTHING.has(code) ? unanswered : undefined;
}

export { hasArrived, markAfter, SESSION_OVER };
