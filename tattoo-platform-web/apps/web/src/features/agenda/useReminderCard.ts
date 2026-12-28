import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import { agendaFailureMessage, agendaKey } from "./agendaQueries.ts";
import type { AppointmentMessage } from "./clientNews.ts";
import type { Reminder, ReminderMark } from "./reminderQueries.ts";
import { isReminderOver, markReminder, openReminder } from "./reminderQueries.ts";

/** What is done with a card: its message prepared, or what became of it stored. */
type Step = ReminderMark | "prepare";

interface ReminderCard {
  /** Does one thing at a time: a press while another is on its way, or before the card is settled, does nothing. */
  take: (step: Step) => void;
  /** What is on its way. */
  pending: Step | undefined;
  /** The message, once it was prepared: it stays, whatever comes of the rest. */
  message: AppointmentMessage | undefined;
  /** Why the last thing pressed did not go through. */
  failure: string | undefined;
}

function failureOf(error: unknown, step: Step | undefined): string | undefined {
  if (error === null || isStudioSwitch(error) || isReminderOver(error)) {
    return undefined;
  }
  return agendaFailureMessage(error, step === "prepare" ? m.session_message_failed : m.agenda_save_failed);
}

interface ReminderCardWork {
  /** Whether the card takes presses yet. */
  isSettled: () => boolean;
  onOver: (reminderId: string, isMissed: boolean) => void;
}

/**
 * Prepares and marks one reminder. `onOver` says that its card is done with: it was marked, or `isMissed`, somebody
 * else handled it, or its session went or moved.
 */
function useReminderCard(studioSlug: string, { id }: Reminder, { isSettled, onOver }: ReminderCardWork): ReminderCard {
  const queryClient = useQueryClient();
  const flight = useSingleFlight();
  const [message, setMessage] = useState<AppointmentMessage>();
  const over = (isMissed: boolean): void => {
    void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
    onOver(id, isMissed);
  };
  const { error, isPending, mutate, variables } = useMutation({
    mutationFn: async (step: Step) => {
      if (step === "prepare") {
        setMessage(await openReminder(id));
      } else {
        await markReminder(id, step);
      }
    },
    // A message that is tried again by itself would mint another link.
    retry: false,
    onSuccess: (_data, step) => {
      if (step !== "prepare") {
        over(false);
      }
    },
    onError: (failed) => {
      if (isReminderOver(failed)) {
        over(true);
      }
    },
    onSettled: flight.end,
  });
  useRecheckWhenLost(error);
  const take = useCallback(
    (step: Step) => {
      if (isSettled() && flight.begin()) {
        mutate(step);
      }
    },
    [flight, isSettled, mutate],
  );
  return { take, pending: isPending ? variables : undefined, message, failure: failureOf(error, variables) };
}

export type { ReminderCardWork };
export { useReminderCard };
