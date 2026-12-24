import { m } from "@/paraglide/messages.js";
import type { StatusState } from "@/ui/StatusBadge.tsx";

import type { Poll } from "./pollQueries.ts";

/** The state in words. */
function stateLabel(state: Poll["state"]): string {
  if (state === "draft") {
    return m.polls_state_draft();
  }
  return state === "open" ? m.polls_state_open() : m.polls_state_closed();
}

/** How a poll's badge looks: an open one is collecting votes. */
function stateBadge(state: Poll["state"]): StatusState {
  return state === "open" ? "good" : "plain";
}

export { stateBadge, stateLabel };
