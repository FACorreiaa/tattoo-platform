import { api } from "@/lib/api.ts";

type VerifyOutcome = "signed-in" | "invalid" | "failed";

const TOKEN_PARAM = "token";
const NO_CONTENT = 204;
const UNAUTHORIZED = 401;

/**
 * One request per token for the life of the page. A sign-in link is single-use, so a second POST (React
 * StrictMode runs effects twice in development; a remount runs them again) would answer "already used"
 * after a successful sign-in. Every caller for a token awaits the same promise. A failure that is not
 * the link's fault is forgotten, so "try again" sends a fresh request.
 */
const attempts = new Map<string, Promise<VerifyOutcome>>();

/** The token in the current address, if there is one. Reads only. */
function tokenInAddress(): string | undefined {
  const token = new URLSearchParams(globalThis.location.search).get(TOKEN_PARAM);
  return token === null || token === "" ? undefined : token;
}

/**
 * Takes the token out of the address bar and the history entry, before anything is sent, so it is in
 * neither the browser history nor a `Referer`. The router's own history state is kept.
 */
function removeTokenFromAddress(): void {
  const url = new URL(globalThis.location.href);
  if (!url.searchParams.has(TOKEN_PARAM)) {
    return;
  }
  url.searchParams.delete(TOKEN_PARAM);
  globalThis.history.replaceState(globalThis.history.state, "", `${url.pathname}${url.search}${url.hash}`);
}

async function send(token: string): Promise<VerifyOutcome> {
  try {
    const { response } = await api.POST("/auth/magic-link/verify", { body: { token } });
    if (response.status === NO_CONTENT) {
      return "signed-in";
    }
    if (response.status === UNAUTHORIZED) {
      return "invalid";
    }
  } catch {
    // A network failure: say so, and allow a retry with the same link.
  }
  attempts.delete(token);
  return "failed";
}

/** Exchanges the token for a session, at most once at a time per token. */
function verifyOnce(token: string): Promise<VerifyOutcome> {
  const running = attempts.get(token);
  if (running !== undefined) {
    return running;
  }
  const attempt = send(token);
  attempts.set(token, attempt);
  return attempt;
}

export type { VerifyOutcome };
export { removeTokenFromAddress, tokenInAddress, verifyOnce };
