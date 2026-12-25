import type { ReactElement } from "react";

import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { AgendaFailed } from "./AgendaFailed.tsx";
import { SkeletonRows } from "./AgendaRow.tsx";
import { ReminderCard } from "./ReminderCard.tsx";
import { RemindersEnd } from "./RemindersEnd.tsx";
import type { ReminderQueueState } from "./useReminderQueue.ts";
import { useReminderQueue } from "./useReminderQueue.ts";

const NOTE_ID = "reminders-note";

interface ReminderQueueProps {
  studioSlug: string;
  /** The day it is in the studio. */
  today: string;
}

/** The queue's cards, one at a time, with "{i} de {n}"; what stands there until it is read, and after the last. */
function Cards({ studioSlug, today, queue }: ReminderQueueProps & { queue: ReminderQueueState }): ReactElement {
  const { data, error, refetch, current, done, missed, hasMoved, headingRef, onOver, isSettled } = queue;
  if (data === undefined) {
    return error === null ? (
      <SkeletonRows />
    ) : (
      <AgendaFailed error={error} failed={m.reminders_failed} refetch={refetch} />
    );
  }
  if (data.reminders.length === 0 && !hasMoved) {
    return <p className="text-base text-muted-foreground">{m.reminders_none()}</p>;
  }
  const noteId = missed === undefined ? undefined : NOTE_ID;
  if (current === undefined) {
    // One end for each read, which counts anew.
    return <RemindersEnd key={queue.readAt} studioSlug={studioSlug} queue={queue} noteId={noteId} />;
  }
  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-muted-foreground tabular-nums">
        {m.queue_progress({ index: formatNumber(done + 1), total: formatNumber(data.reminders.length) })}
      </p>
      <ReminderCard
        key={current.id}
        reminder={current}
        studioSlug={studioSlug}
        timeZone={data.timeZone}
        today={today}
        headingRef={headingRef}
        noteId={noteId}
        isSettled={isSettled}
        onOver={onOver}
      />
    </div>
  );
}

/** The reminders to send by hand, and above them the note about one that was not to be sent any more. */
function ReminderQueue({ studioSlug, today }: ReminderQueueProps): ReactElement {
  const queue = useReminderQueue(studioSlug);
  const { missed } = queue;
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-4">
      {/* Always there, so that its words are announced; and read with the heading that takes the focus as they come. */}
      <output id={NOTE_ID} className={missed === undefined ? "sr-only" : "text-base"}>
        {missed === undefined ? undefined : m.reminder_not_needed({ name: missed.clientName })}
      </output>
      <Cards studioSlug={studioSlug} today={today} queue={queue} />
    </div>
  );
}

export { ReminderQueue };
