import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { addDays } from "@/lib/studioTime.ts";
import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { fetchDays, mondayOf, oneDay, weekFrom } from "./agendaDays.ts";
import { AGENDA, OTHER, OWN } from "./agendaFixtures.ts";

const READ = "GET /agenda";

function agendaIn(timeZone: string): Handler {
  return json(200, { ...AGENDA, timeZone, artists: [OWN, OTHER] });
}

/** The ranges asked for, as `from/to`. */
function ranges(seen: readonly SeenRequest[]): string[] {
  return seen.map(({ query }) => {
    const params = new URLSearchParams(query);
    return `${params.get("from")}/${params.get("to")}`;
  });
}

describe("days of the calendar", () => {
  it.each([
    ["2027-01-04", "2027-01-04"],
    ["2027-01-10", "2027-01-04"],
    ["2027-01-01", "2026-12-28"],
    ["2028-02-29", "2028-02-28"],
  ])("puts %s in the week of Monday %s", (day, monday) => {
    expect(mondayOf(day)).toBe(monday);
  });

  it("counts days over a month and a leap year", () => {
    expect([addDays("2028-02-28", 2), addDays("2027-01-04", -7)]).toStrictEqual(["2028-03-01", "2026-12-28"]);
  });
});

describe(fetchDays, () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    restoreHostZone();
  });

  it.each([
    ["the clocks going forward", "2027-03-24", "2027-03-21T23:00:00.000Z/2027-03-28T22:00:00.000Z"],
    ["the clocks going back", "2027-10-31", "2027-10-24T22:00:00.000Z/2027-10-31T23:00:00.000Z"],
  ])("asks for seven whole days of the studio, with %s", async (_what, day, range) => {
    expect.assertions(2);

    setHostZone("Europe/Madrid");
    const seen = stubApi({ [READ]: agendaIn("Europe/Madrid") });
    const { days } = await fetchDays(weekFrom(day));

    expect(ranges(seen)).toStrictEqual([range]);
    expect(days).toHaveLength(7);
  });

  it("takes the studio's today, not the browser's", async () => {
    expect.assertions(3);

    // Sunday evening in New York is Monday morning in Madrid.
    vi.setSystemTime(new Date("2027-01-11T01:00:00Z"));
    setHostZone("America/New_York");
    const seen = stubApi({ [READ]: agendaIn("Europe/Madrid") });
    const week = await fetchDays(weekFrom(undefined));

    expect(week.today).toBe("2027-01-11");
    expect(week.days[0]).toBe("2027-01-11");
    // The studio's zone is only known from the first answer, so the range is asked for again in it.
    expect(ranges(seen).at(-1)).toBe("2027-01-10T23:00:00.000Z/2027-01-17T23:00:00.000Z");
  });

  it("asks once when the browser's days are the studio's", async () => {
    expect.assertions(2);

    vi.setSystemTime(new Date("2027-01-04T09:00:00Z"));
    setHostZone("Europe/Paris");
    const seen = stubApi({ [READ]: agendaIn("Europe/Madrid") });
    const today = await fetchDays(oneDay);

    expect(today.days).toStrictEqual(["2027-01-04"]);
    expect(ranges(seen)).toStrictEqual(["2027-01-03T23:00:00.000Z/2027-01-04T23:00:00.000Z"]);
  });

  it("shows everyone when the artist asked for is not one of the studio's any more", async () => {
    expect.assertions(2);

    setHostZone("Europe/Madrid");
    const gone = json(404, { code: "artist_not_found", message: "" });
    const seen = stubApi({ [READ]: onceThen(gone, agendaIn("Europe/Madrid")) });
    const { artists } = await fetchDays(weekFrom("2027-01-04"), "40000000-0000-4000-8000-000000000009");

    expect(artists).toHaveLength(2);
    expect(seen.map(({ query }) => new URLSearchParams(query).has("artistId"))).toStrictEqual([true, false]);
  });
});
