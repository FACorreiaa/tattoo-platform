import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { clockTime, dayTitle } from "@/lib/studioText.ts";
import { dayInStudio } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import type { ArtistNames } from "./agendaText.ts";
import { nameOn, personOf } from "./agendaText.ts";
import { SessionBadges } from "./SessionBadges.tsx";
import type { BlockOfDay, OccupiedOfDay } from "./weekRows.ts";

/** Read between the two hours; the eye has the column. */
const UNTIL = " – ";
const ROW = "flex min-h-14 flex-wrap items-start gap-x-4 gap-y-1 py-3";
/** All after the hours: under them, rather than out of the page, when large text leaves less than this. */
const REST = "flex min-w-0 flex-1 basis-24 flex-wrap items-start gap-x-4 gap-y-1";
/** What the row is about. The badges go under it, not under the hours, when there is no room beside it. */
const ABOUT = "flex min-w-0 flex-1 basis-24 flex-col gap-1";

interface TimesProps {
  startsAt: string;
  endsAt: string;
  timeZone: string;
}

/** From when, over until when: a column of its own, so the hours of a day line up. */
function Times({ startsAt, endsAt, timeZone }: TimesProps): ReactElement {
  return (
    <span className="flex w-20 shrink-0 flex-col gap-1 whitespace-nowrap tabular-nums">
      <span className="text-base font-medium">{clockTime(startsAt, timeZone)}</span>
      <span className="sr-only">{UNTIL}</span>
      <span className="text-sm text-muted-foreground">{clockTime(endsAt, timeZone)}</span>
    </span>
  );
}

interface SessionRowProps {
  session: Appointment;
  timeZone: string;
  /** Whose session it is, by the artist's id; left out where that is plain. */
  names?: ArtistNames;
  /** The day it is in the studio: the row then says its own day, as no heading does. */
  today?: string | undefined;
}

/** One session: its hours, the client, the service, and how it stands. The whole row opens it. */
function SessionRow({ session, timeZone, names, today }: SessionRowProps): ReactElement {
  const { artistId, endsAt, id, serviceName, startsAt } = session;
  const facts = [
    today === undefined ? undefined : dayTitle(dayInStudio(startsAt, timeZone), today, true),
    serviceName,
    nameOn(names, artistId),
  ];
  const params = useMemo(() => ({ appointmentId: id }), [id]);
  return (
    <li>
      <Link
        to="/app/agenda/$appointmentId"
        params={params}
        className={`group transition-colors duration-fast ease-out hover:bg-card ${ROW}`}
      >
        <Times startsAt={startsAt} endsAt={endsAt} timeZone={timeZone} />
        <span className={REST}>
          <span className={ABOUT}>
            <span className="text-base font-semibold wrap-anywhere text-foreground group-hover:text-primary-text">
              {personOf(session)}
            </span>
            <span className="text-sm wrap-anywhere text-muted-foreground">
              {facts.filter((fact) => fact !== undefined).join(" · ")}
            </span>
          </span>
          <span className="flex max-w-full shrink-0 flex-col items-end gap-1">
            <SessionBadges session={session} />
          </span>
        </span>
      </Link>
    </li>
  );
}

interface BlockRowProps {
  row: BlockOfDay;
  timeZone: string;
  names?: ArtistNames;
}

/** Time off, or a busy time read from the artist's own calendar, on one day. Muted: nothing to do there. */
function BlockRow({ row, timeZone, names }: BlockRowProps): ReactElement {
  const { block, endsAt, isWholeDay, startsAt } = row;
  const isFromCalendar = block.source === "google";
  const facts = [isFromCalendar ? undefined : (block.note ?? undefined), nameOn(names, block.artistId)].filter(
    (fact) => fact !== undefined,
  );
  return (
    <li className={`${ROW} text-muted-foreground`}>
      {isWholeDay ? (
        <span className="w-20 shrink-0 text-sm">{m.agenda_all_day()}</span>
      ) : (
        <Times startsAt={startsAt} endsAt={endsAt} timeZone={timeZone} />
      )}
      <span className={ABOUT}>
        <span className="text-base">{isFromCalendar ? m.agenda_block_google() : m.agenda_block()}</span>
        {facts.length === 0 ? undefined : <span className="text-sm wrap-anywhere">{facts.join(" · ")}</span>}
      </span>
    </li>
  );
}

/** Another artist's session, to a guest: when, and whose. Muted, as time off: it opens nothing. */
function OccupiedRow({ row, timeZone }: { row: OccupiedOfDay; timeZone: string }): ReactElement {
  const { artistName, endsAt, startsAt } = row.time;
  return (
    <li className={`${ROW} text-muted-foreground`}>
      <Times startsAt={startsAt} endsAt={endsAt} timeZone={timeZone} />
      <span className={ABOUT}>
        <span className="text-base">{m.agenda_occupied()}</span>
        {artistName === undefined ? undefined : <span className="text-sm wrap-anywhere">{artistName}</span>}
      </span>
    </li>
  );
}

const SKELETON_WIDTHS = ["w-40", "w-52", "w-36"] as const;

/** Rows on their way, shaped as the real ones. */
function SkeletonRows(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-border border-y border-border">
        {SKELETON_WIDTHS.map((width) => (
          <li key={width} className={ROW}>
            <span className="h-4 w-20 shrink-0 rounded-sm bg-muted motion-safe:animate-pulse" />
            <span className="flex min-w-0 flex-col gap-2">
              <span className={`h-4 max-w-full rounded-sm bg-muted motion-safe:animate-pulse ${width}`} />
              <span className="h-3 w-32 rounded-sm bg-muted motion-safe:animate-pulse" />
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

export { BlockRow, OccupiedRow, SessionRow, SkeletonRows };
