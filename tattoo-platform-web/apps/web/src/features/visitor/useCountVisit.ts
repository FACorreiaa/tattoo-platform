import { useEffect } from "react";

import type { Page } from "./beacon.ts";
import { beacon } from "./beacon.ts";

/** `sessionStorage` key, followed by the page and the studio's slug: this tab's session was counted there. */
const VISIT_KEY_PREFIX = "tp.visit.";

/** True the first time in this tab's session. A browser with no storage is counted each time. */
function isFirst(key: string): boolean {
  try {
    if (sessionStorage.getItem(key) !== null) {
      return false;
    }
    sessionStorage.setItem(key, "1");
  } catch {
    // No storage (a locked-down browser): too many visits rather than none.
  }
  return true;
}

/**
 * Counts that `page` of the studio was opened, once per browser session: going back to it, or reloading it, is
 * the same visit. Only a mark that it was counted stays in the browser, until the tab closes; the API keeps a
 * number for the day and nothing about who came. No page: nothing is counted.
 */
function useCountVisit(slug: string, page: Page | undefined): void {
  useEffect(() => {
    if (page !== undefined && isFirst(`${VISIT_KEY_PREFIX}${page}.${slug}`)) {
      beacon(slug, { kind: page });
    }
  }, [slug, page]);
}

export { useCountVisit, VISIT_KEY_PREFIX };
