import { toInstant, addDays } from "@/lib/studioTime.ts";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment, BusyBlock, OccupiedTime } from "./agendaQueries.ts";

interface SessionOfDay {
  kind: "session";
  key: string;
  session: Appointment;
  startsAt: string;
}

/** Time off, cut to one day. */
interface BlockOfDay {
  kind: "block";
  key: string;
  block: BusyBlock;
  startsAt: string;
  endsAt: string;
  isWholeDay: boolean;
}

/** Another artist's session, as a guest is told of it. */
interface OccupiedOfDay {
  kind: "occupied";
  key: string;
  time: OccupiedTime;
  startsAt: string;
}

type DayRow = BlockOfDay | OccupiedOfDay | SessionOfDay;

interface DayRows {
  day: string;
  rows: readonly DayRow[];
}

/** The part of `block` between two midnights; undefined when it is on other days. */
function blockBetween(block: BusyBlock, midnight: string, next: string): BlockOfDay | undefined {
  const from = Math.max(Date.parse(block.startsAt), Date.parse(midnight));
  const to = Math.min(Date.parse(block.endsAt), Date.parse(next));
  if (from >= to) {
    return undefined;
  }
  const isWholeDay = from === Date.parse(midnight) && to === Date.parse(next);
  const [startsAt, endsAt] = [new Date(from).toISOString(), new Date(to).toISOString()];
  return { kind: "block", key: block.id, block, startsAt, endsAt, isWholeDay };
}

/**
 * What each day of the week has, by start; a day with nothing is left out. A session is on the day it starts, or
 * on the first day when it began before. One that waits for its outcome is listed first on the page, so not here.
 */
function weekRows({ appointments, busy, days, needsOutcome, occupied = [], timeZone }: AgendaDays): DayRows[] {
  const waiting = new Set(needsOutcome.map(({ id }) => id));
  const sessions = appointments.filter(({ id }) => !waiting.has(id));
  return days
    .map((day, index): DayRows => {
      const midnight = toInstant(day, "00:00", timeZone);
      const next = toInstant(addDays(day, 1), "00:00", timeZone);
      const startsHere = ({ startsAt }: Pick<OccupiedTime, "startsAt">): boolean => {
        const start = Date.parse(startsAt);
        return start < Date.parse(next) && (index === 0 || start >= Date.parse(midnight));
      };
      const rows: DayRow[] = [
        ...busy.map((block) => blockBetween(block, midnight, next)).filter((row) => row !== undefined),
        ...occupied
          .filter((time) => startsHere(time))
          .map((time, nth): OccupiedOfDay => ({
            kind: "occupied",
            key: `${time.startsAt}-${nth}`,
            time,
            startsAt: time.startsAt,
          })),
        ...sessions
          .filter((session) => startsHere(session))
          .map((session): SessionOfDay => ({ kind: "session", key: session.id, session, startsAt: session.startsAt })),
      ];
      return { day, rows: rows.toSorted((one, other) => Date.parse(one.startsAt) - Date.parse(other.startsAt)) };
    })
    .filter(({ rows }) => rows.length > 0);
}

export type { BlockOfDay, DayRow, DayRows, OccupiedOfDay };
export { weekRows };
