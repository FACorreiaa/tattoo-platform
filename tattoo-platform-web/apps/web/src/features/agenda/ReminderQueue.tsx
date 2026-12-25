import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { AgendaFailed } from "./AgendaFailed.tsx";
import { SkeletonRows } from "./AgendaRow.tsx";
import { ReminderCard } from "./ReminderCard.tsx";
import { remindersQuery } from "./reminderQueries.ts";

interface ReminderQueueProps {
  studioSlug: string;
  /** The day it is in the studio. */
  today: string;
}

interface Handled {
  ids: ReadonlySet<string>;
  /** The last one handled, when it was not to be sent any more. */
  missed?: string | undefined;
}

const NOTHING_YET: Handled = { ids: new Set() };

/**
 * The reminders to send by hand, one card at a time, with "{i} de {n}". The queue is read once when it opens, and each
 * card done with is set aside here, so the next one never jumps. The focus goes to the next card's heading, and at the
 * end to "Lembretes em dia", but not to the first card.
 */
function ReminderQueue({ studioSlug, today }: ReminderQueueProps): ReactElement {
  const { data, error, refetch } = useQuery(remindersQuery(studioSlug));
  const [handled, setHandled] = useState(NOTHING_YET);
  // oxlint-disable-next-line unicorn/no-null -- as `useRef` types an element
  const heading = useRef<HTMLHeadingElement>(null);
  const done = handled.ids.size;
  useEffect(() => {
    if (done > 0) {
      heading.current?.focus();
    }
  }, [done]);
  const onOver = useCallback((id: string, isMissed: boolean) => {
    setHandled(({ ids }) => ({ ids: new Set([...ids, id]), missed: isMissed ? id : undefined }));
  }, []);
  if (data === undefined) {
    return error === null ? (
      <SkeletonRows />
    ) : (
      <AgendaFailed error={error} failed={m.reminders_failed} refetch={refetch} />
    );
  }
  const { reminders, timeZone } = data;
  if (reminders.length === 0) {
    return <p className="text-base text-muted-foreground">{m.reminders_none()}</p>;
  }
  const current = reminders.find(({ id }) => !handled.ids.has(id));
  const missed = reminders.find(({ id }) => id === handled.missed);
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-4">
      {current === undefined ? undefined : (
        <p className="text-sm text-muted-foreground tabular-nums">
          {m.queue_progress({ index: formatNumber(done + 1), total: formatNumber(reminders.length) })}
        </p>
      )}
      <output className="text-base empty:hidden">
        {missed === undefined ? undefined : m.reminder_not_needed({ name: missed.clientName })}
      </output>
      {current === undefined ? (
        <div className="flex flex-col gap-2">
          <h2 ref={heading} tabIndex={-1} className="text-xl font-semibold">
            {m.reminders_done()}
          </h2>
          <p className="text-base text-muted-foreground">{m.reminders_none()}</p>
        </div>
      ) : (
        <ReminderCard
          key={current.id}
          reminder={current}
          studioSlug={studioSlug}
          timeZone={timeZone}
          today={today}
          headingRef={heading}
          onOver={onOver}
        />
      )}
    </div>
  );
}

export { ReminderQueue };
