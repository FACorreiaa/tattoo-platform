import type { ReactElement } from "react";

import { isRefusal, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { agendaFailureMessage } from "./agendaQueries.ts";
import type { TimeOffPages } from "./useTimeOffPages.ts";

/**
 * The button that lists six more weeks. When they do not come it says why, and the same button, which still has
 * the focus, tries again.
 */
function MoreTimeOff({ pages }: { pages: TimeOffPages }): ReactElement {
  const { moreError, isLoadingMore, loadMore } = pages;
  const hasFailed = moreError !== undefined && moreError !== null;
  return (
    <div className="flex flex-col items-start gap-4">
      {hasFailed && !isStudioSwitch(moreError) ? (
        <ErrorNote>{agendaFailureMessage(moreError, () => m.agenda_time_off_more_failed())}</ErrorNote>
      ) : undefined}
      <Button isPending={isLoadingMore} onPress={loadMore}>
        {hasFailed && !isRefusal(moreError) ? m.common_retry() : m.agenda_time_off_more()}
      </Button>
    </div>
  );
}

export { MoreTimeOff };
