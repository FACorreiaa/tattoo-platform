import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { agendaKey } from "./agendaQueries.ts";
import type { Reminder, ReminderQueueRead } from "./reminderQueries.ts";
import { remindersQuery } from "./reminderQueries.ts";
import type { CardFocus } from "./useCardFocus.ts";
import { useCardFocus } from "./useCardFocus.ts";

interface Handled {
  /** The queue they were in: read again, it starts afresh. */
  of: ReminderQueueRead | undefined;
  ids: ReadonlySet<string>;
  /** The last one handled, when it was not to be sent any more. */
  missed?: string | undefined;
}

const NOTHING_YET: Handled = { of: undefined, ids: new Set() };

interface ReminderQueueState extends CardFocus {
  data: ReminderQueueRead | undefined;
  error: unknown;
  refetch: () => Promise<unknown>;
  /** The card to show; undefined when there is none left. */
  current: Reminder | undefined;
  /** How many were handled. */
  done: number;
  /** The one before this card, when it was not to be sent any more. */
  missed: Reminder | undefined;
  /** Whether anything was handled or read again: an empty queue is then its end. */
  hasMoved: boolean;
  onOver: (reminderId: string, isMissed: boolean) => void;
  /** Reads the queue again, and how many the agenda counts. */
  onMore: () => void;
  isReading: boolean;
  /** When the queue was read. */
  readAt: number;
}

/**
 * The queue as it was read when it opened, and which of its cards are done with: set aside here, so that the next one
 * never jumps. It is read again only when "Ver os seguintes" asks for it.
 */
function useReminderQueue(studioSlug: string): ReminderQueueState {
  const queryClient = useQueryClient();
  const { data, dataUpdatedAt, error, isFetching, refetch } = useQuery(remindersQuery(studioSlug));
  const [last, setLast] = useState(NOTHING_YET);
  const [hasMoved, setHasMoved] = useState(false);
  const handled = last.of === data ? last : NOTHING_YET;
  const done = handled.ids.size;
  const focus = useCardFocus(data, done);
  const onOver = useCallback(
    (id: string, isMissed: boolean) => {
      setLast(({ of, ids }) => ({
        of: data,
        ids: new Set([...(of === data ? ids : []), id]),
        missed: isMissed ? id : undefined,
      }));
      setHasMoved(true);
    },
    [data],
  );
  const onMore = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
    void refetch();
  }, [queryClient, refetch, studioSlug]);
  return {
    data,
    error,
    refetch,
    current: data?.reminders.find(({ id }) => !handled.ids.has(id)),
    done,
    missed: data?.reminders.find(({ id }) => id === handled.missed),
    hasMoved,
    ...focus,
    onOver,
    onMore,
    isReading: isFetching,
    readAt: dataUpdatedAt,
  };
}

export type { ReminderQueueState };
export { useReminderQueue };
