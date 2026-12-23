import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { AgendaFailed } from "./AgendaFailed.tsx";
import { SkeletonRows } from "./AgendaRow.tsx";

interface AgendaStateProps {
  data: unknown;
  error: unknown;
  refetch: () => Promise<unknown>;
}

/** What stands where the agenda's rows will be: rows on their way, or why there are none. Nothing once it is here. */
function AgendaState({ data, error, refetch }: AgendaStateProps): ReactElement | undefined {
  if (data !== undefined) {
    return undefined;
  }
  return error === null ? (
    <SkeletonRows />
  ) : (
    <AgendaFailed error={error} failed={m.agenda_days_failed} refetch={refetch} />
  );
}

export { AgendaState };
