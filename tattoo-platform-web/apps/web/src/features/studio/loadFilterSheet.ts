import type { FilterSheet } from "./FilterSheet.tsx";

/** The filter sheet's chunk. On its own so that a failed or slow arrival can be handled, and tested. */
function loadFilterSheet(): Promise<{ FilterSheet: typeof FilterSheet }> {
  return import("./FilterSheet.tsx");
}

export { loadFilterSheet };
