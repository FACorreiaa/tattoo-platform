import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import type { AgendaDays } from "./agendaDays.ts";
import { weekQuery } from "./agendaDays.ts";

/** An agenda, and the artist in the address it was asked with. */
interface LastAgenda {
  agenda: AgendaDays;
  artist: string | undefined;
}

/** The last agenda that was here: `data`, or the one before it while that is on its way or could not be read. */
function useLastAgenda(data: AgendaDays | undefined, artist: string | undefined): LastAgenda | undefined {
  const [last, setLast] = useState<LastAgenda>();
  if (data !== undefined && (last?.agenda !== data || last.artist !== artist)) {
    const next = { agenda: data, artist };
    setLast(next);
    return next;
  }
  return last;
}

interface WeekRead extends Pick<UseQueryResult<AgendaDays, unknown>, "data" | "error" | "refetch"> {
  last: LastAgenda | undefined;
}

/** A week of one artist or of everyone, and the last agenda there was. */
function useWeek(studioSlug: string, week: string | undefined, artist: string | undefined): WeekRead {
  const { data, error, refetch } = useQuery(weekQuery(studioSlug, week, artist));
  return { data, error, refetch, last: useLastAgenda(data, artist) };
}

export { useWeek };
