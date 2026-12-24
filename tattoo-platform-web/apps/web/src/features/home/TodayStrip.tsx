import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { todayQuery } from "@/features/agenda/agendaDays.ts";
import { newIntakesQuery } from "@/features/intakes/intakeQueries.ts";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

/** The API lists this many sessions to close, at most. */
const MOST_TO_CLOSE = 50;
/** To the eye; a screen reader gets words. */
const UNKNOWN = "—";
const NUMBER = "text-2xl font-semibold tabular-nums";

interface FigureProps {
  label: string;
  to: "/app/agenda" | "/app/intakes";
  /** Undefined until it is known. */
  count: number | undefined;
  /** It will not be known: the answer did not come. */
  hasFailed: boolean;
  /** The most the API counts to. */
  most?: number | undefined;
}

function Count({ count, hasFailed, most }: Pick<FigureProps, "count" | "hasFailed" | "most">): ReactElement {
  if (count !== undefined) {
    return (
      <span className={`${NUMBER} ${count === 0 ? "text-muted-foreground" : "text-foreground"}`}>
        {formatNumber(count)}
        {count === most ? "+" : undefined}
      </span>
    );
  }
  return hasFailed ? (
    <span className={`${NUMBER} text-muted-foreground`}>
      <span aria-hidden="true">{UNKNOWN}</span>
      <span className="sr-only">{m.home_figure_unknown()}</span>
    </span>
  ) : (
    <span className="flex h-8 items-center">
      <output className="sr-only">{m.common_loading()}</output>
      <span aria-hidden="true" className="h-6 w-8 rounded-sm bg-muted motion-safe:animate-pulse" />
    </span>
  );
}

/** One figure, and the way to what it counts. */
function Figure({ label, to, count, hasFailed, most }: FigureProps): ReactElement {
  return (
    <li className="min-w-0">
      <Link
        to={to}
        className="flex h-full flex-col justify-between gap-1 py-4 transition-colors duration-fast ease-out hover:bg-card"
      >
        <span className="text-sm text-muted-foreground">{label}</span>
        <Count count={count} hasFailed={hasFailed} most={most} />
      </Link>
    </li>
  );
}

/**
 * What waits for the staff today, in one line of figures: the home's own exception to "no big-number tiles"
 * (DESIGN.md section 5). Read from the answers the sections below and the menu ask for anyway. A figure that
 * could not be read says so, and never 0.
 */
function TodayStrip({ studioSlug }: { studioSlug: string }): ReactElement {
  const agenda = useQuery(todayQuery(studioSlug));
  const intakes = useQuery(newIntakesQuery(studioSlug));
  const { appointments, needsOutcome, requests } = agenda.data ?? {};
  return (
    <section aria-label={m.agenda_today()}>
      <ul className="grid grid-cols-2 gap-x-4 border-y border-border sm:grid-cols-4">
        <Figure
          label={m.agenda_today_title()}
          to="/app/agenda"
          count={appointments?.length}
          hasFailed={agenda.isError}
        />
        <Figure
          label={m.inbox_home_title()}
          to="/app/intakes"
          count={intakes.data?.counts.new}
          hasFailed={intakes.isError}
        />
        <Figure label={m.home_bookings()} to="/app/agenda" count={requests?.length} hasFailed={agenda.isError} />
        <Figure
          label={m.agenda_to_close()}
          to="/app/agenda"
          count={needsOutcome?.length}
          hasFailed={agenda.isError}
          most={MOST_TO_CLOSE}
        />
      </ul>
    </section>
  );
}

export { TodayStrip };
