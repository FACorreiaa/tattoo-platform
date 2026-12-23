import { parseDate } from "@internationalized/date";
import { useSearch } from "@tanstack/react-router";
import { useMemo } from "react";

const ID = /^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/u;

/** The agenda's address: any day of the week shown, and whose. Left out, this week and everyone. */
interface AgendaSearch {
  week?: string;
  artist?: string;
}

function idOf(value: unknown): string | undefined {
  return typeof value === "string" && ID.test(value) ? value : undefined;
}

function dayOf(value: unknown): string | undefined {
  try {
    return typeof value === "string" ? parseDate(value).toString() : undefined;
  } catch {
    return undefined;
  }
}

/** The search to link to, without what is left out. */
function agendaSearch(week: string | undefined, artist: string | undefined): AgendaSearch {
  return { ...(week === undefined ? {} : { week }), ...(artist === undefined ? {} : { artist }) };
}

/**
 * The week and the artist in the address. Read here and not by the route's `validateSearch`: a route's options ship
 * with every public page. What is not a day or an id is as if it were not there.
 */
function useAgendaSearch(): AgendaSearch {
  const { week, artist }: Readonly<Record<string, unknown>> = useSearch({ strict: false });
  return useMemo(() => agendaSearch(dayOf(week), idOf(artist)), [artist, week]);
}

export type { AgendaSearch };
export { agendaSearch, idOf, useAgendaSearch };
