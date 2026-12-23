import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import type { AgendaArtist } from "./agendaQueries.ts";
import { weekdayName, weekOf } from "./weekForm.ts";

/** An artist's booking switch and weekly hours, to read: for an assistant, and for an artist looking at another. */
function ArtistHours({ artist }: { artist: AgendaArtist }): ReactElement {
  const { bookableOnline, rules } = artist;
  const week = useMemo(() => weekOf(rules), [rules]);
  return (
    <div className="flex flex-col gap-6">
      <p className="text-base">{bookableOnline ? m.agenda_bookable_yes() : m.agenda_bookable_no()}</p>
      <div className="flex flex-col gap-4">
        <h3 className="text-base font-semibold">{m.agenda_week()}</h3>
        <dl className="border-t border-border">
          {week.map((ranges, index) => (
            <div
              key={weekdayName(index)}
              className="flex min-h-14 items-center justify-between gap-4 border-b border-border py-3"
            >
              <dt className="text-base font-medium">{weekdayName(index)}</dt>
              <dd className="flex flex-col items-end text-base text-muted-foreground tabular-nums">
                {ranges.length === 0 ? m.agenda_closed() : undefined}
                {ranges.map(({ key, start, end }) => (
                  <span key={key}>{`${start} – ${end}`}</span>
                ))}
              </dd>
            </div>
          ))}
        </dl>
      </div>
    </div>
  );
}

export { ArtistHours };
