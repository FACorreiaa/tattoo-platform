import { useQueryClient } from "@tanstack/react-query";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import {
  calendarFailureMessage,
  followRefusal,
  isConnectionOver,
  startConnecting,
  useConnectionQuery,
} from "./calendarQueries.ts";
import { useLeaveTo } from "./useLeaveTo.ts";

interface ConnectCalendar {
  connect: () => void;
  /** The address is on its way, or the browser is on its way to it. */
  isPending: boolean;
  failure: string | undefined;
}

/** Sends this tab to Google to connect, or to connect again. */
function useConnectCalendar(studioSlug: string): ConnectCalendar {
  const queryClient = useQueryClient();
  const { queryKey } = useConnectionQuery(studioSlug);
  const { leave, isPending, error } = useLeaveTo({
    start: startConnecting,
    queryKey,
    onError: (failure) => {
      followRefusal(queryClient, queryKey, failure);
    },
  });
  const isSaid = error === null || isStudioSwitch(error) || isConnectionOver(error);
  return {
    connect: leave,
    isPending,
    failure: isSaid ? undefined : calendarFailureMessage(error, () => m.calendar_connect_failed()),
  };
}

export { useConnectCalendar };
