/** `sessionStorage` key, followed by the studio's slug: "Agora não" was pressed in this tab's session. */
const LATER_KEY_PREFIX = "tp.insights.later.";

/** True when this session already said "Agora não" for the studio. A browser with no storage says no. */
function saidLater(slug: string): boolean {
  try {
    return sessionStorage.getItem(`${LATER_KEY_PREFIX}${slug}`) !== null;
  } catch {
    return false;
  }
}

/** Remembers "Agora não" until the tab's session ends: the notice is not shown, or downloaded, again. */
function rememberLater(slug: string): void {
  try {
    sessionStorage.setItem(`${LATER_KEY_PREFIX}${slug}`, "1");
  } catch {
    // No storage (a locked-down browser): the notice comes back on the next page, which is the safe side.
  }
}

export { LATER_KEY_PREFIX, rememberLater, saidLater };
