import { m } from "@/paraglide/messages.js";

import type { Poll } from "./pollQueries.ts";

/** The state in words. */
function stateLabel(state: Poll["state"]): string {
  if (state === "draft") {
    return m.polls_state_draft();
  }
  return state === "open" ? m.polls_state_open() : m.polls_state_closed();
}

export { stateLabel };
