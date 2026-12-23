import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { AgendaDays } from "./agendaDays.ts";
import { todayQuery } from "./agendaDays.ts";
import { SessionRow } from "./AgendaRow.tsx";
import { AgendaState } from "./AgendaState.tsx";
import { artistNames } from "./agendaText.ts";
import { PAGE_LINK } from "./pageLink.ts";

function Sessions({ agenda: { appointments, artists, timeZone } }: { agenda: AgendaDays }): ReactElement {
  if (appointments.length === 0) {
    return <p className="text-base text-muted-foreground">{m.agenda_today_none()}</p>;
  }
  const names = artistNames(artists, true);
  return (
    <ul className="divide-y divide-border border-y border-border">
      {appointments.map((session) => (
        <SessionRow key={session.id} session={session} timeZone={timeZone} names={names} />
      ))}
    </ul>
  );
}

/** The home's sessions of today in the studio, for staff, with the way to the agenda. None: one line that says so. */
function TodaySessions({ studioSlug }: { studioSlug: string }): ReactElement {
  const { data, error, refetch } = useQuery(todayQuery(studioSlug));
  return (
    <section aria-labelledby="today-title" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-x-4">
        <h2 id="today-title" className="text-xl font-semibold">
          {m.agenda_today_title()}
        </h2>
        <Link to="/app/agenda" className={PAGE_LINK}>
          {m.agenda_open()}
        </Link>
      </div>
      <AgendaState data={data} error={error} refetch={refetch} />
      {data === undefined ? undefined : <Sessions agenda={data} />}
    </section>
  );
}

export { TodaySessions };
