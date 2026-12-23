import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import { agendaFailureMessage } from "./agendaQueries.ts";
import type { AppointmentMessage, News } from "./clientNews.ts";
import { openAppointmentMessage } from "./clientNews.ts";

interface ClientMessage {
  prepare: () => void;
  isPending: boolean;
  message: AppointmentMessage | undefined;
  /** Why it could not be prepared. */
  failure: string | undefined;
}

function isOutdated(error: unknown): boolean {
  return codeOf(error) === "invalid_transition";
}

/** Prepares the message about `news` when asked, once at a time. */
function useClientMessage(news: News): ClientMessage {
  const queryClient = useQueryClient();
  const flight = useSingleFlight();
  const { data, error, isPending, mutate } = useMutation({
    mutationFn: () => openAppointmentMessage(news),
    onError: (failure) => {
      if (isOutdated(failure)) {
        void queryClient.invalidateQueries({ queryKey: ["agenda"] });
      }
    },
    onSettled: flight.end,
  });
  useRecheckWhenLost(error);
  const prepare = useCallback(() => {
    if (flight.begin()) {
      mutate();
    }
  }, [flight, mutate]);
  const say = isOutdated(error) ? m.session_message_outdated : m.session_message_failed;
  const failure = error === null || isStudioSwitch(error) ? undefined : agendaFailureMessage(error, say);
  return { prepare, isPending, message: data, failure };
}

export { useClientMessage };
