import type { ReactElement } from "react";

import { dayTitle } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";

import type { AgendaDays } from "./agendaDays.ts";
import { BlockRow, OccupiedRow, SessionRow } from "./AgendaRow.tsx";
import type { ArtistNames } from "./agendaText.ts";
import type { DayRow, DayRows } from "./weekRows.ts";
import { weekRows } from "./weekRows.ts";

function Row({ row, timeZone, names }: { row: DayRow; timeZone: string; names: ArtistNames }): ReactElement {
  if (row.kind === "session") {
    return <SessionRow session={row.session} timeZone={timeZone} names={names} />;
  }
  return row.kind === "occupied" ? (
    <OccupiedRow row={row} timeZone={timeZone} />
  ) : (
    <BlockRow row={row} timeZone={timeZone} names={names} />
  );
}

interface DayProps extends DayRows {
  agenda: AgendaDays;
  names: ArtistNames;
}

function Day({ day, rows, agenda: { timeZone, today }, names }: DayProps): ReactElement {
  const headingId = `day-${day}`;
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-2">
      <h3 id={headingId} className="flex flex-wrap items-center gap-2 text-base font-semibold">
        <span>{dayTitle(day, today)}</span> {day === today ? <Badge>{m.agenda_today()}</Badge> : undefined}
      </h3>
      <ul className="divide-y divide-border border-y border-border">
        {rows.map((row) => (
          <Row key={row.key} row={row} timeZone={timeZone} names={names} />
        ))}
      </ul>
    </section>
  );
}

/** The days of the week that have something, or one sentence when none does. */
function WeekDays({ agenda, names }: { agenda: AgendaDays; names: ArtistNames }): ReactElement {
  const days = weekRows(agenda);
  if (days.length === 0) {
    return <p className="text-base text-muted-foreground">{m.agenda_week_empty()}</p>;
  }
  return (
    <div className="flex flex-col gap-8">
      {days.map(({ day, rows }) => (
        <Day key={day} day={day} rows={rows} agenda={agenda} names={names} />
      ))}
    </div>
  );
}

/** The sessions that are over and have no outcome, whatever the week shown; nothing when there are none. */
function ToClose({ agenda, names }: { agenda: AgendaDays; names: ArtistNames }): ReactElement | undefined {
  const { needsOutcome, timeZone, today } = agenda;
  if (needsOutcome.length === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby="agenda-to-close" className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <h2 id="agenda-to-close" className="text-xl font-semibold">
          {m.agenda_to_close()}
        </h2>
        <p className="text-base text-muted-foreground">{m.agenda_to_close_lead()}</p>
      </div>
      <ul className="divide-y divide-border border-y border-border">
        {needsOutcome.map((session) => (
          <SessionRow key={session.id} session={session} timeZone={timeZone} names={names} today={today} />
        ))}
      </ul>
    </section>
  );
}

export { ToClose, WeekDays };
