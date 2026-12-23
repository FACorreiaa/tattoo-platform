import type { ReactElement } from "react";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isRefusal, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { agendaFailureMessage } from "./agendaQueries.ts";

interface AgendaFailedProps {
  error: unknown;
  /** What to say for a failure no refusal code explains. */
  failed: () => string;
  refetch: () => Promise<unknown>;
}

/**
 * Why the agenda could not be read, in words, and "Tentar outra vez" unless the API refused. A studio switched in
 * another tab is said once, by the console's notice, and a lost session rechecks `/me`.
 */
function AgendaFailed({ error, failed, refetch }: AgendaFailedProps): ReactElement | undefined {
  useRecheckWhenLost(error);
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  return isStudioSwitch(error) ? undefined : (
    <div className="flex flex-col items-start gap-4">
      <ErrorNote>{agendaFailureMessage(error, failed)}</ErrorNote>
      {isRefusal(error) ? undefined : <Button onPress={retry}>{m.common_retry()}</Button>}
    </div>
  );
}

export { AgendaFailed };
