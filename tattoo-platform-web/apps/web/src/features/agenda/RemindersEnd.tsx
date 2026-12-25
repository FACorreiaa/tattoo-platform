import type { ReactElement } from "react";
import { useEffect } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { AgendaFailed } from "./AgendaFailed.tsx";
import { agendaFailureMessage } from "./agendaQueries.ts";
import { useCountLeft } from "./useCountLeft.ts";
import type { ReminderQueueState } from "./useReminderQueue.ts";

interface RemindersEndProps {
  studioSlug: string;
  queue: ReminderQueueState;
  /** The note that is read with the heading, when there is one. */
  noteId: string | undefined;
}

/**
 * The end of the queue: "Lembretes em dia", or, when the agenda still counts some (more than one read lists, or new
 * ones), that there are more, and "Ver os seguintes". Until the agenda was read again nobody knows which, and it says
 * neither.
 */
function RemindersEnd({ studioSlug, queue, noteId }: RemindersEndProps): ReactElement {
  const { headingRef, takeFocus, error, isReading, onMore } = queue;
  const { left, error: uncounted, refetch } = useCountLeft(studioSlug);
  const isCounted = left !== undefined;
  useEffect(() => {
    // The focus waited in what this heading replaced. Whoever took it elsewhere meanwhile keeps it.
    if (isCounted && document.activeElement === document.body) {
      takeFocus();
    }
  }, [isCounted, takeFocus]);
  if (!isCounted) {
    return (
      <div key="counting" ref={headingRef} tabIndex={-1} aria-describedby={noteId}>
        {uncounted === null ? (
          <output className="sr-only">{m.common_loading()}</output>
        ) : (
          <AgendaFailed error={uncounted} failed={m.reminders_failed} refetch={refetch} />
        )}
      </div>
    );
  }
  const hasMore = left > 0;
  return (
    <div key="counted" className="flex flex-col items-start gap-4">
      <div className="flex flex-col gap-2">
        <h2 ref={headingRef} tabIndex={-1} aria-describedby={noteId} className="text-xl font-semibold">
          {hasMore ? m.reminders_more() : m.reminders_done()}
        </h2>
        {hasMore ? undefined : <p className="text-base text-muted-foreground">{m.reminders_none()}</p>}
      </div>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{agendaFailureMessage(error, m.reminders_failed)}</ErrorNote>
      )}
      {hasMore ? (
        <Button className="max-w-full py-1 whitespace-normal" isPending={isReading} onPress={onMore}>
          {m.reminders_next()}
        </Button>
      ) : undefined}
    </div>
  );
}

export { RemindersEnd };
