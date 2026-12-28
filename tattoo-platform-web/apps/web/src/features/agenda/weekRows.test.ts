import { describe, expect, it } from "vite-plus/test";

import type { AgendaDays } from "./agendaDays.ts";
import { AGENDA, HOLIDAY, session } from "./agendaFixtures.ts";
import type { DayRow } from "./weekRows.ts";
import { weekRows } from "./weekRows.ts";

const WEEK: AgendaDays = {
  ...AGENDA,
  busy: [],
  today: "2027-01-04",
  days: ["2027-01-04", "2027-01-05", "2027-01-06", "2027-01-07", "2027-01-08", "2027-01-09", "2027-01-10"],
};

/** What a row is: a session's id, another artist's name, or a block's times that day. */
function short(row: DayRow): string {
  if (row.kind === "occupied") {
    return `${row.time.artistName ?? "?"} ${row.startsAt}`;
  }
  return row.kind === "session" ? row.session.id : `${row.startsAt} ${row.endsAt} ${row.isWholeDay ? "whole" : "part"}`;
}

/** The days that have rows, with what each row is. */
function rowsOf(patch: Partial<AgendaDays>): Record<string, string[]> {
  const days = weekRows({ ...WEEK, ...patch });
  return Object.fromEntries(days.map(({ day, rows }) => [day, rows.map((row) => short(row))]));
}

describe(weekRows, () => {
  it("groups by the studio's day, by start, and leaves out the days with nothing", () => {
    const late = session({ id: "late", startsAt: "2027-01-05T23:30:00Z", endsAt: "2027-01-06T00:30:00Z" });
    const early = session({ id: "early", startsAt: "2027-01-06T08:00:00Z", endsAt: "2027-01-06T09:00:00Z" });
    const days = rowsOf({ appointments: [early, late] });

    expect(days).toStrictEqual({ "2027-01-06": ["late", "early"] });
  });

  it("shows time off on every day it covers, with the hours of that day", () => {
    const off = { ...HOLIDAY, startsAt: "2027-01-04T17:00:00Z", endsAt: "2027-01-06T09:00:00Z" };
    const days = rowsOf({ busy: [off] });

    expect(Object.values(days)).toStrictEqual([
      ["2027-01-04T17:00:00.000Z 2027-01-04T23:00:00.000Z part"],
      ["2027-01-04T23:00:00.000Z 2027-01-05T23:00:00.000Z whole"],
      ["2027-01-05T23:00:00.000Z 2027-01-06T09:00:00.000Z part"],
    ]);
  });

  it("puts another artist's session among a guest's own, with nothing but when it is and whose", () => {
    const own = session({ id: "own", startsAt: "2027-01-05T10:00:00Z", endsAt: "2027-01-05T11:00:00Z" });
    const days = rowsOf({
      appointments: [own],
      occupied: [
        { startsAt: "2027-01-05T12:00:00Z", endsAt: "2027-01-05T13:00:00Z" },
        { artistName: "Leonor", startsAt: "2027-01-05T09:00:00Z", endsAt: "2027-01-05T10:00:00Z" },
        { artistName: "Leonor", startsAt: "2027-01-03T22:30:00Z", endsAt: "2027-01-03T23:30:00Z" },
      ],
    });

    expect(days).toStrictEqual({
      "2027-01-04": ["Leonor 2027-01-03T22:30:00Z"],
      "2027-01-05": ["Leonor 2027-01-05T09:00:00Z", "own", "? 2027-01-05T12:00:00Z"],
    });
  });

  it("lists a session that waits for its outcome only there, and one that began before the week on its first day", () => {
    const over = session({ id: "over" });
    const sunday = session({ id: "sunday", startsAt: "2027-01-03T22:30:00Z", endsAt: "2027-01-03T23:30:00Z" });

    expect(rowsOf({ appointments: [over], needsOutcome: [over] })).toStrictEqual({});
    expect(rowsOf({ appointments: [sunday] })["2027-01-04"]).toStrictEqual(["sunday"]);
  });
});
