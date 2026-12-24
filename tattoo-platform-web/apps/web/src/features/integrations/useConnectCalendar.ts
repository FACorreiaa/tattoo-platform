import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import { calendarFailureMessage, followRefusal, isConnectionOver, startConnecting } from "./calendarQueries.ts";

interface ConnectCalendar {
  connect: () => void;
  /** The address is on its way, or the browser is on its way to it. */
  isPending: boolean;
  failure: string | undefined;
}

/**
 * Sends this tab to Google to connect, or to connect again. It stays pending until the page is gone: a second
 * address would make the first one useless.
 */
function useConnectCalendar(studioSlug: string): ConnectCalendar {
  const queryClient = useQueryClient();
  const [isLeaving, setIsLeaving] = useState(false);
  const { mutate, isPending, error } = useMutation({
    mutationFn: startConnecting,
    onSuccess: (url) => {
      setIsLeaving(true);
      globalThis.location.assign(url);
    },
    onError: (failure) => {
      followRefusal(queryClient, studioSlug, failure);
    },
  });
  useRecheckWhenLost(error);
  useEffect(() => {
    // Back from Google without an answer, a phone shows the page as it was put away.
    const back = ({ persisted }: PageTransitionEvent): void => {
      if (persisted) {
        setIsLeaving(false);
      }
    };
    globalThis.addEventListener("pageshow", back);
    return () => {
      globalThis.removeEventListener("pageshow", back);
    };
  }, []);
  const connect = useCallback(() => {
    mutate();
  }, [mutate]);
  const isSaid = error === null || isStudioSwitch(error) || isConnectionOver(error);
  return {
    connect,
    isPending: isPending || isLeaving,
    failure: isSaid ? undefined : calendarFailureMessage(error, () => m.calendar_connect_failed()),
  };
}

export { useConnectCalendar };
