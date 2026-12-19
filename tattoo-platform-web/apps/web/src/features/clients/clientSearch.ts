/**
 * `?q=` is the client list's search text, on the home and on `/app/clients`. Dependency-free: route
 * options ship with every page.
 */
interface ClientSearch {
  // oxlint-disable-next-line eslint/id-length -- the address's own parameter: /app/clients?q=ana
  q?: string;
}

/** The router reads `?q=123` as a number; it is still search text. */
function validateClientSearch(search: Record<string, unknown>): ClientSearch {
  const raw = search["q"];
  const text = typeof raw === "number" ? String(raw) : raw;
  // oxlint-disable-next-line eslint/id-length -- as above
  return typeof text === "string" && text !== "" ? { q: text } : {};
}

export type { ClientSearch };
export { validateClientSearch };
