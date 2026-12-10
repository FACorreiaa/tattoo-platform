const UNAUTHORIZED = 401;
const SERVER_ERROR = 500;

/** A request the API refused: its status and the `code` of its error body, when it had one. */
class ApiFailureError extends Error {
  public override name = "ApiFailureError";
  public readonly status: number;
  public readonly code: string | undefined;
  /** The error body's message, such as `invalid field: phone`. Never shown; parsed only where the contract says so. */
  public readonly detail: string | undefined;

  public constructor(what: string, response: Response, error: unknown) {
    super(`${what} answered ${response.status}`);
    this.status = response.status;
    const body = typeof error === "object" && error !== null ? error : {};
    this.code = "code" in body && typeof body.code === "string" ? body.code : undefined;
    this.detail = "message" in body && typeof body.message === "string" ? body.message : undefined;
  }
}

/** The error body's `code`, for an `ApiFailureError`; undefined for anything else. */
function codeOf(error: unknown): string | undefined {
  return error instanceof ApiFailureError ? error.code : undefined;
}

/**
 * The session or its studio went away mid-visit: a 401, or a 403 `no_active_studio`. Only these mean
 * the console should recheck `/me`. A 403 `guest_spot_inactive` is an answer to show, not a reason to
 * recheck: `/me` would come back the same and the page would ask again.
 */
function isSessionLost(error: unknown): boolean {
  return error instanceof ApiFailureError && (error.status === UNAUTHORIZED || error.code === "no_active_studio");
}

/**
 * A write refused because the studio was switched in another tab (409 `studio_changed`). The console's
 * notice says so and `/me` is rechecked (`lib/api.ts`), so the page adds no message of its own.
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
