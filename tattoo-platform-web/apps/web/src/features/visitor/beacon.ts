/** What a visitor looked at: a style chosen in the gallery, or a post opened. */
type Signal = { kind: "style_view"; styleId: string } | { kind: "post_view"; postId: string };

/**
 * Tells the studio's API that the visitor viewed something, with `navigator.sendBeacon`: it is queued by
 * the browser, survives leaving the page and has no answer to wait for (the API always says 204). Every
 * visitor sends it; the API decides whether it counts for a client (a live personal link with consent)
 * or only moves the anonymous counter.
 */
function beacon(slug: string, signal: Signal): void {
  // Old or locked-down browsers have no sendBeacon; a view that is not counted costs the visitor nothing.
  if (typeof navigator.sendBeacon !== "function") {
    return;
  }
  // A Blob typed as JSON: a plain string would go out as text/plain, which the API answers with 415.
  navigator.sendBeacon(
    `/api/public/studios/${slug}/signals`,
    new Blob([JSON.stringify(signal)], { type: "application/json" }),
  );
}

export type { Signal };
export { beacon };
