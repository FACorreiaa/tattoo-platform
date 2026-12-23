import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";

import { dayInStudio, formatInStudio, toInstant } from "./studioTime.ts";

const LISBON = "Europe/Lisbon";
const NEW_YORK = "America/New_York";
const CLOCK: Intl.DateTimeFormatOptions = { hour: "2-digit", minute: "2-digit" };

/** The instant without its seconds, as `2027-03-28 01:00` in UTC. */
function utc(iso: string): string {
  return new Date(iso).toISOString().slice(0, "2027-03-28T01:00".length).replace("T", " ");
}

describe("studio time, on a device in New York", () => {
  beforeEach(() => {
    setHostZone(NEW_YORK);
  });

  afterEach(restoreHostZone);

  it("names the studio's day, not the device's nor UTC's", () => {
    expect.assertions(2);

    expect(dayInStudio("2027-07-01T23:30:00Z", LISBON)).toBe("2027-07-02");
    expect(dayInStudio("2027-07-01T23:30:00Z", "Atlantic/Azores")).toBe("2027-07-01");
  });

  it("shows the studio's own hour for a time typed there", () => {
    expect.assertions(3);

    const instant = toInstant("2027-03-29", "10:00", LISBON);

    expect(new Date(instant).getHours()).toBe(5);
    expect(utc(instant)).toBe("2027-03-29 09:00");
    expect(formatInStudio(instant, LISBON, "pt-PT", CLOCK)).toBe("10:00");
  });

  it("shows the studio's own day", () => {
    expect.assertions(1);

    const instant = toInstant("2027-07-05", "00:30", LISBON);

    expect(formatInStudio(instant, LISBON, "en", { day: "numeric", month: "long" })).toBe("July 5");
  });

  // The rules of WallTime in tattoo-platform-api/internal/features/agenda/slots.go, and rows of its tests.
  it.each([
    { when: "before the clocks go forward", zone: LISBON, wall: "2027-03-28 00:30", expected: "2027-03-28 00:30" },
    { when: "in the gap: the jump", zone: LISBON, wall: "2027-03-28 01:30", expected: "2027-03-28 01:00" },
    { when: "at the start of the gap: the jump", zone: LISBON, wall: "2027-03-28 01:00", expected: "2027-03-28 01:00" },
    { when: "at the end of the gap", zone: LISBON, wall: "2027-03-28 02:00", expected: "2027-03-28 01:00" },
    { when: "after it", zone: LISBON, wall: "2027-03-28 02:30", expected: "2027-03-28 01:30" },
    { when: "before the clocks go back", zone: LISBON, wall: "2027-10-31 00:30", expected: "2027-10-30 23:30" },
    { when: "twice: the first", zone: LISBON, wall: "2027-10-31 01:30", expected: "2027-10-31 00:30" },
    { when: "once again after that", zone: LISBON, wall: "2027-10-31 02:00", expected: "2027-10-31 02:00" },
    { when: "in winter", zone: LISBON, wall: "2027-01-11 09:00", expected: "2027-01-11 09:00" },
    { when: "behind UTC", zone: NEW_YORK, wall: "2027-01-11 22:00", expected: "2027-01-12 03:00" },
    { when: "behind UTC, in the gap", zone: NEW_YORK, wall: "2027-03-14 02:30", expected: "2027-03-14 07:00" },
    { when: "behind UTC, twice", zone: NEW_YORK, wall: "2027-11-07 01:30", expected: "2027-11-07 05:30" },
    {
      when: "with a gap of half an hour",
      zone: "Australia/Lord_Howe",
      wall: "2027-10-03 02:10",
      expected: "2027-10-02 15:30",
    },
  ])("reads a wall time $when", ({ zone, wall, expected }) => {
    expect.assertions(1);

    const [day = "", time = ""] = wall.split(" ");

    expect(utc(toInstant(day, time, zone))).toBe(expected);
  });
});
