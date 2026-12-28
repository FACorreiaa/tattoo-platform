import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { addDays } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import { DAYS_IN_WEEK } from "./agendaDays.ts";
import type { AgendaSearch } from "./agendaSearch.ts";
import { agendaSearch, useAgendaSearch } from "./agendaSearch.ts";

// `isPresent` says when "Hoje" is current; by itself the router would mark it on every week.
const EXACT = { exact: true };
const NO_ROUTER_STYLES = {};

interface WeekNavProps {
  monday: string;
  /** Whether the week shown is the one it is in the studio, whatever the address says. */
  isPresent: boolean;
  artist: string | undefined;
}

/** The week before, this one and the one after: links, so back returns and a week can be opened by its address. */
function WeekNav({ monday, isPresent, artist }: WeekNavProps): ReactElement {
  const { reminders } = useAgendaSearch();
  const { previous, present, next } = useMemo(() => {
    const to = (week?: string): AgendaSearch => agendaSearch({ week, artist, reminders });
    return {
      previous: to(addDays(monday, -DAYS_IN_WEEK)),
      present: to(),
      next: to(addDays(monday, DAYS_IN_WEEK)),
    };
  }, [artist, monday, reminders]);
  return (
    <nav aria-label={m.agenda_weeks()} className="flex flex-wrap gap-2">
      <Link
        to="/app/agenda"
        search={previous}
        resetScroll={false}
        aria-label={m.agenda_previous_week()}
        className={linkButtonStyles("ghost")}
      >
        {m.agenda_previous()}
      </Link>
      <Link
        to="/app/agenda"
        search={present}
        resetScroll={false}
        aria-current={isPresent ? "page" : undefined}
        activeOptions={EXACT}
        activeProps={NO_ROUTER_STYLES}
        aria-label={m.agenda_this_week()}
        className={linkButtonStyles("ghost")}
      >
        {m.agenda_today()}
      </Link>
      <Link
        to="/app/agenda"
        search={next}
        resetScroll={false}
        aria-label={m.agenda_next_week()}
        className={linkButtonStyles("ghost")}
      >
        {m.agenda_next()}
      </Link>
    </nav>
  );
}

export { WeekNav };
