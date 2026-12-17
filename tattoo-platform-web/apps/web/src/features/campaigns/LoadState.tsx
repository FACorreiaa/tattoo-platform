import type { ReactElement } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { campaignFailureMessage } from "./campaignQueries.ts";
import { useRecheckWhenLost } from "./useRecheckWhenLost.ts";

interface LoadStateProps {
  isPending: boolean;
  error: unknown;
  /** What to say for a failure no refusal code explains. */
  failed: () => string;
}

/**
 * While a campaign read is on its way, "A carregar…"; when it fails, why, in words. A studio switched in
 * another tab is said once, by the console's notice, and a lost session rechecks `/me`.
 */
function LoadState({ isPending, error, failed }: LoadStateProps): ReactElement | undefined {
  useRecheckWhenLost(error);
  if (isPending && (error === null || error === undefined)) {
    return <output className="text-base text-muted-foreground">{m.common_loading()}</output>;
  }
  if (error !== null && error !== undefined && !isStudioSwitch(error)) {
    return <ErrorNote>{campaignFailureMessage(error, failed)}</ErrorNote>;
  }
  return undefined;
}

export type { LoadStateProps };
export { LoadState };
