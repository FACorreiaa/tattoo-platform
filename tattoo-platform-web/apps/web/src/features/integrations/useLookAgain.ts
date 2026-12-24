import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useState } from "react";

import { isRefusal, retryOnlyFailures } from "@/lib/apiFailure.ts";

import type { CalendarConnection, CalendarInfo } from "./calendarQueries.ts";
import { useConnectionQuery } from "./calendarQueries.ts";

const LOOK_AGAIN_MS = 5000;
/** What takes longer is seen when the artist comes back to the tab. */
const LOOK_FOR_MS = 60_000;

/** What jobs are doing since the artist connected, or saved. */
interface Look {
  /** The reading there was then: the one that is awaited is another. */
  lastReadAt: string | undefined;
}

interface LookAgainOptions {
  studioSlug: string;
  connection: CalendarConnection;
  /** Undefined while the list is not there. */
  calendars: readonly CalendarInfo[] | undefined;
  /** The artist has just come back from connecting it. */
  isNew: boolean;
}

function isAwaited({ lastReadAt }: Look, { connection, calendars }: LookAgainOptions): boolean {
  const isReading = connection.canReadBusy && (calendars?.some(({ selected }) => selected) ?? true);
  return (connection.canWrite && !connection.calendarReady) || (isReading && connection.lastReadAt === lastReadAt);
}

/**
 * Reads the connection again by itself while a job is about to change it: every 5 s, for a minute at most from the
 * moment the artist came back connected or saved, whatever the reads answer (rulings R84 and R87). It stops once
 * there is nothing to wait for, or when the API refuses. Gives what starts the minute, at a save.
 */
function useLookAgain(options: LookAgainOptions): (lastReadAt: string | undefined) => void {
  const { studioSlug, connection, isNew } = options;
  const [look, setLook] = useState<Look | undefined>(isNew ? { lastReadAt: connection.lastReadAt } : undefined);
  useEffect(() => {
    if (look === undefined) {
      return undefined;
    }
    const minute = setTimeout(() => {
      setLook(undefined);
    }, LOOK_FOR_MS);
    return () => {
      clearTimeout(minute);
    };
  }, [look]);
  const isLooking = look !== undefined && isAwaited(look, options);
  // The card reads it, as every page does; this only adds the looks. After one that fails comes the next.
  useQuery({
    ...useConnectionQuery(studioSlug),
    retry: isLooking ? false : retryOnlyFailures,
    refetchOnMount: false,
    refetchInterval: ({ state }) => (isLooking && !isRefusal(state.error) ? LOOK_AGAIN_MS : false),
  });
  return useCallback((lastReadAt) => {
    setLook({ lastReadAt });
  }, []);
}

export { useLookAgain };
