import { parseDate } from "@internationalized/date";
import { useSearch } from "@tanstack/react-router";
import { useMemo } from "react";

const ID = /^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/u;

/**
 * The agenda's address: any day of the week shown, whose, and whether the queue of reminders is open. Left out, this
 * week, everyone and closed.
 */
interface AgendaSearch {
  week?: string;
  artist?: string;
  reminders?: "open";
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
function agendaSearch({
  week,
  artist,
  reminders,
}: {
  [Field in keyof AgendaSearch]?: AgendaSearch[Field] | undefined;
}): AgendaSearch {
  return {
    ...(week === undefined ? {} : { week }),
    ...(artist === undefined ? {} : { artist }),
    ...(reminders === undefined ? {} : { reminders }),
  };
}

/**
 * What the address says. Read here and not by the route's `validateSearch`: a route's options ship
 * with every public page. What is not a day or an id is as if it were not there.
 */
function useAgendaSearch(): AgendaSearch {
  const { week, artist, reminders }: Readonly<Record<string, unknown>> = useSearch({ strict: false });
  return useMemo(
    () =>
      agendaSearch({ week: dayOf(week), artist: idOf(artist), reminders: reminders === "open" ? "open" : undefined }),
    [artist, reminders, week],
  );
}

export type { AgendaSearch };
export { agendaSearch, idOf, useAgendaSearch };
