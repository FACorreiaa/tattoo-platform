import type { ReactElement } from "react";

import { isRefusal, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { intakeFailureMessage } from "./intakeQueries.ts";

interface LoadFailedProps {
  error: unknown;
  /** What to say for a failure no refusal code explains. */
  failed: () => string;
  /** Left out where the page has its own way to ask again. */
  onRetry?: (() => void) | undefined;
}

/**
 * Why a read failed, in words, and "Tentar de novo" unless the API refused it. A studio switched in another tab
 * is said once, by the console's notice.
 */
function LoadFailed({ error, failed, onRetry }: LoadFailedProps): ReactElement | undefined {
  if (error === undefined || error === null || isStudioSwitch(error)) {
    return undefined;
  }
  return (
    <div className="flex flex-col items-start gap-4">
      <ErrorNote>{intakeFailureMessage(error, failed)}</ErrorNote>
      {onRetry === undefined || isRefusal(error) ? undefined : (
        <Button variant="ghost" onPress={onRetry}>
          {m.common_retry()}
        </Button>
      )}
    </div>
  );
}

export { LoadFailed };
