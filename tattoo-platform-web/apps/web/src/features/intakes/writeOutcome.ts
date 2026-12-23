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
  return { text: intakeFailureMessage(error, fallback), isError: true, takesFocus: false };
}

/** Whether someone else changed the request first. */
function isOutdated(error: Error): boolean {
  const code = codeOf(error);
  return code === "invalid_transition" || code === "intake_has_client";
}

/** What to say then: that the card shows how the request is now, only when `isShown`. */
function changedElsewhere(isShown: boolean): Outcome {
  return {
    text: isShown ? m.inbox_changed_elsewhere() : m.inbox_changed_reload(),
    isError: true,
    takesFocus: isShown,
  };
}

/** A status that could not be changed. */
function moveFailed(error: Error): Outcome | undefined {
  return outcomeOf(error, m.inbox_change_failed);
}

/** A client that could not be made. */
function convertFailed(error: Error): Outcome | undefined {
  return outcomeOf(error, m.inbox_convert_failed);
}

/** A request that could not be erased. */
function eraseFailed(error: Error): Outcome | undefined {
  return outcomeOf(error, m.inbox_delete_failed);
}

export type { Outcome };
export { changedElsewhere, convertFailed, eraseFailed, isOutdated, movedTo, moveFailed };
