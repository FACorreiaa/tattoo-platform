import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import type { AgendaDays } from "./agendaDays.ts";
import { weekQuery } from "./agendaDays.ts";
import { useAgendaSearch } from "./agendaSearch.ts";

interface CountLeft extends Pick<UseQueryResult<AgendaDays, unknown>, "error" | "refetch"> {
  /** Undefined until the agenda was read again. */
  left: number | undefined;
}

/**
 * How many reminders the agenda counts after the last card: from the read which that card asked for, never from the
 * one before it. Known once, it changes only with a later one: a week on its way does not take it back.
 */
function useCountLeft(studioSlug: string): CountLeft {
  const { week, artist } = useAgendaSearch();
  const { data, error, fetchStatus, refetch } = useQuery(weekQuery(studioSlug, week, artist));
  const [left, setLeft] = useState<number>();
  // While it is read, and when that fails, the agenda still has the count from before.
  const isRead = data !== undefined && error === null && fetchStatus === "idle";
  if (isRead && left !== data.remindersToSend) {
    setLeft(data.remindersToSend);
  }
  return { left, error, refetch };
}

export { useCountLeft };
