const UNAUTHORIZED = 401;
const SERVER_ERROR = 500;

/** A request the API refused: its status and the `code` of its error body, when it had one. */
class ApiFailureError extends Error {
  public override name = "ApiFailureError";
  public readonly status: number;
  public readonly code: string | undefined;

  public constructor(what: string, response: Response, error: unknown) {
    super(`${what} answered ${response.status}`);
    this.status = response.status;
    const body = typeof error === "object" && error !== null ? error : {};
    // Only the code: clients switch on it, and the message is never read.
    this.code = "code" in body && typeof body.code === "string" ? body.code : undefined;
  }
}

/** The error body's `code`, for an `ApiFailureError`; undefined for anything else. */
function codeOf(error: unknown): string | undefined {
  return error instanceof ApiFailureError ? error.code : undefined;
}

/** The refusals that mean the console should recheck `/me`, which then decides what to show. */
const RECHECK_CODES: ReadonlySet<string> = new Set(["no_active_studio", "guest_spot_inactive"]);

/**
 * The session, its studio or a guest's access went away mid-visit: a 401, a 403 `no_active_studio`, or
 * a 403 `guest_spot_inactive` (the spot's window closed, or it was cancelled). Each means the console
 * should recheck `/me`; for a guest, the gate then shows the spot's status instead of the page.
 *
 * It cannot loop. Callers recheck once when their own query or write fails with one of these, never
 * again while the error stands, and a page does not ask again because `/me` came back: if `/me` still
 * says the spot is active, the page keeps showing the refusal.
 */
function isSessionLost(error: unknown): boolean {
  return (
    error instanceof ApiFailureError &&
    (error.status === UNAUTHORIZED || (error.code !== undefined && RECHECK_CODES.has(error.code)))
  );
}

/**
 * A read or write refused because the studio was switched in another tab (409 `studio_changed`). The
 * console's notice says so and `/me` is rechecked (`lib/api.ts`), so the page adds no message of its own.
 */
function isStudioSwitch(error: unknown): boolean {
  return codeOf(error) === "studio_changed";
}

/** The API answered with a 4xx: asking again gets the same answer, so there is no "try again". */
function isRefusal(error: unknown): boolean {
  return error instanceof ApiFailureError && error.status < SERVER_ERROR;
}

/** Retry a server error or a dropped connection once; never a refusal, so a guest-spot 403 cannot loop. */
function retryOnlyFailures(count: number, error: unknown): boolean {
  return count < 1 && !isRefusal(error);
}

export { ApiFailureError, codeOf, isRefusal, isSessionLost, isStudioSwitch, retryOnlyFailures };
