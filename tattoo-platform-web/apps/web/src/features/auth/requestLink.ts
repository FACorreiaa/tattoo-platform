import { apiClient } from "@/lib/api.ts";
import { getLocale } from "@/paraglide/runtime.js";

/** Shape only: something@something.tld. Whether an account exists is never checked or shown here. */
const EMAIL_SHAPE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/u;

function looksLikeEmail(address: string): boolean {
  return EMAIL_SHAPE.test(address);
}

type RequestOutcome = "sent" | "too-many" | "failed";

const TOO_MANY_REQUESTS = 429;

/**
 * `POST /auth/magic-link` in the current locale, so the email arrives in the language on screen.
 * "sent" when the API accepted it, which it does for any address; "too-many" when this connection has
 * asked too often, which depends on the connection and not the address; "failed" otherwise.
 */
async function requestLink(email: string): Promise<RequestOutcome> {
  try {
    const { response } = await apiClient.POST("/auth/magic-link", { body: { email, locale: getLocale() } });
    if (response.ok) {
      return "sent";
    }
    return response.status === TOO_MANY_REQUESTS ? "too-many" : "failed";
  } catch {
    return "failed";
  }
}

export type { RequestOutcome };
export { looksLikeEmail, requestLink };
