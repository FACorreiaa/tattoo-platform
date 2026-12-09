/**
 * Set just before a real locale change and cleared by the next `LocaleSwitcher` to mount, which takes
 * focus back: `LocaleBoundary` remounts the tree on a change, so the select that had focus is replaced.
 * Choosing the locale already active remounts nothing and must not set it, or the next switcher to
 * mount (on another page, much later) would steal focus.
 */
const refocus = { pending: false };

/** True between a locale change and the next switcher mount. */
function isLocaleChangePending(): boolean {
  return refocus.pending;
}

export { isLocaleChangePending, refocus };
