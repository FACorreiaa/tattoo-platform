// `null` is localStorage's own "absent", and the signature is the one Task 12 and the tests share.
/* oxlint-disable unicorn/no-null */
import { defineCustomClientStrategy, getLocale, setLocale as setParaglideLocale } from "@/paraglide/runtime.js";

type AppLocale = "pt-PT" | "en" | "es";

const LOCALES: readonly AppLocale[] = ["pt-PT", "en", "es"];
const DEFAULT_LOCALE: AppLocale = "pt-PT";
/** Where the choice lives. Task 12 also sends it as `locale` on `POST /auth/magic-link`. */
const LOCALE_STORAGE_KEY = "tp.locale";

/** Each locale in its own language. Endonyms are never translated. */
const ENDONYMS: Readonly<Record<AppLocale, string>> = {
  "pt-PT": "Português",
  en: "English",
  es: "Español",
};

/** Same mapping as the API's `i18n.Negotiate`: the primary subtag decides, in any case (`pt-BR` is `pt-PT`). */
function fromTag(tag: string): AppLocale | undefined {
  const base = tag.trim().toLowerCase().split(/[-_]/u)[0] ?? "";
  switch (base) {
    case "pt": {
      return "pt-PT";
    }
    case "es": {
      return "es";
    }
    case "en": {
      return "en";
    }
    default: {
      return undefined;
    }
  }
}

/**
 * The stored choice if it is supported; otherwise the first supported browser language, in order;
 * otherwise pt-PT. Pure: no DOM, no storage.
 */
function resolveInitialLocale(stored: string | null, navigatorLanguages: readonly string[]): AppLocale {
  const fromStorage = stored === null ? undefined : fromTag(stored);
  if (fromStorage !== undefined) {
    return fromStorage;
  }
  for (const language of navigatorLanguages) {
    const match = fromTag(language);
    if (match !== undefined) {
      return match;
    }
  }
  return DEFAULT_LOCALE;
}

function readStored(): string | null {
  try {
    return localStorage.getItem(LOCALE_STORAGE_KEY);
  } catch {
    // Storage access can be denied (private mode, blocked cookies); the browser languages still apply.
    return null;
  }
}

const listeners = new Set<() => void>();

// Paraglide asks this on every message call, so a stored choice wins and a first visit follows the browser.
defineCustomClientStrategy("custom-tp", {
  getLocale: () => resolveInitialLocale(readStored(), navigator.languages),
  setLocale: (locale) => {
    try {
      localStorage.setItem(LOCALE_STORAGE_KEY, locale);
    } catch {
      // Not persisted; the choice still holds for this page view through the listeners.
    }
  },
});

/** Keeps `<html lang>` in step: screen readers pick the voice from it. Call once at start-up. */
function syncDocumentLanguage(): void {
  document.documentElement.lang = getLocale();
}

/** Persists the choice, updates `<html lang>` and tells `useLocale` subscribers. No page reload. */
function setLocale(locale: AppLocale): void {
  void setParaglideLocale(locale, { reload: false });
  syncDocumentLanguage();
  for (const listener of listeners) {
    listener();
  }
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export type { AppLocale };
export {
  DEFAULT_LOCALE,
  ENDONYMS,
  LOCALE_STORAGE_KEY,
  LOCALES,
  resolveInitialLocale,
  setLocale,
  subscribe,
  syncDocumentLanguage,
};
