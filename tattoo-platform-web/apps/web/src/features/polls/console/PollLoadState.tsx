import type { ReactElement } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { pollFailureMessage } from "./pollQueries.ts";

interface PollLoadStateProps {
  isPending: boolean;
  error: unknown;
  /** What to say for a failure no refusal code explains. */
  failed: () => string;
}

/**
 * While a poll read is on its way, "A carregar…"; when it fails, why, in words. A studio switched in another
 * tab is said once, by the console's notice, and a lost session rechecks `/me`.
 */
function PollLoadState({ isPending, error, failed }: PollLoadStateProps): ReactElement | undefined {
  useRecheckWhenLost(error);
  if (isPending && (error === null || error === undefined)) {
    return <output className="text-base text-muted-foreground">{m.common_loading()}</output>;
  }
  if (error !== null && error !== undefined && !isStudioSwitch(error)) {
    return <ErrorNote>{pollFailureMessage(error, failed)}</ErrorNote>;
  }
  return undefined;
}

export { PollLoadState };
