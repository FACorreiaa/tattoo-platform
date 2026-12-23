import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { IntakeStatus } from "./intakeQueries.ts";
import { intakeFailureMessage, isIntakeGone } from "./intakeQueries.ts";
import { FILTER_LABELS } from "./statusFilter.ts";

/** What the last press on a card came to, said next to its buttons. */
interface Outcome {
  text: string;
  isError: boolean;
  /** The pressed button has gone with the old status, so focus goes to these words. */
  takesFocus: boolean;
}

function movedTo(status: IntakeStatus): Outcome {
  return { text: m.inbox_moved({ status: FILTER_LABELS[status]() }), isError: false, takesFocus: true };
}

/** What to say about a refused or failed write. Undefined when something else on the page says it. */
function outcomeOf(error: Error, fallback: () => string): Outcome | undefined {
  if (isStudioSwitch(error) || isIntakeGone(error)) {
    return undefined;
  }
  return codeOf(error) === "invalid_transition"
    ? { text: m.inbox_changed_elsewhere(), isError: true, takesFocus: true }
    : { text: intakeFailureMessage(error, fallback), isError: true, takesFocus: false };
}

/** A status that could not be changed. */
function moveFailed(error: Error): Outcome | undefined {
  return outcomeOf(error, m.inbox_change_failed);
}

/** A client that could not be made. */
function convertFailed(error: Error): Outcome | undefined {
  return outcomeOf(error, m.inbox_convert_failed);
}

export type { Outcome };
export { convertFailed, movedTo, moveFailed };
