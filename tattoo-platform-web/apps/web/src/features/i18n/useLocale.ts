import { useSyncExternalStore } from "react";

import { getLocale } from "@/paraglide/runtime.js";

import type { AppLocale } from "./locale.ts";
import { DEFAULT_LOCALE, subscribe } from "./locale.ts";

/** The active locale, re-read whenever `setLocale` runs. */
function useLocale(): AppLocale {
  return useSyncExternalStore(subscribe, getLocale, () => DEFAULT_LOCALE);
}

export { useLocale };
