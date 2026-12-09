import { api } from "@/lib/api.ts";
import { getLocale } from "@/paraglide/runtime.js";

/** Shape only: something@something.tld. Whether an account exists is never checked or shown here. */
const EMAIL_SHAPE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/u;

function looksLikeEmail(address: string): boolean {
  return EMAIL_SHAPE.test(address);
}

/**
 * `POST /auth/magic-link` in the current locale, so the email arrives in the language on screen. True
 * when the API accepted it, which it does for any address; false only when the request failed.
 */
async function requestLink(email: string): Promise<boolean> {
  try {
    const { response } = await api.POST("/auth/magic-link", { body: { email, locale: getLocale() } });
    return response.ok;
  } catch {
    return false;
  }
}

export { looksLikeEmail, requestLink };
