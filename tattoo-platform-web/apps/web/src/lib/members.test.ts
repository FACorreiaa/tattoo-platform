import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { januaryDay, restoreHostZone, setHostZone } from "@/testing/hostZone.ts";

import { formatSpotDates } from "./members.ts";

describe(formatSpotDates, () => {
  // West of UTC, a date read as midnight UTC and shown in the local zone falls on the day before.
  beforeEach(() => {
    setHostZone("America/Los_Angeles");
  });

  afterEach(restoreHostZone);

  it("shows a spot's first and last days as written, in a viewer's zone west of UTC", () => {
    const shown = formatSpotDates({ startsOn: "2027-01-06", endsOn: "2027-01-06" });

    expect(new Intl.DateTimeFormat().resolvedOptions().timeZone).toBe("America/Los_Angeles");
    expect(shown).toBe(januaryDay(6));
  });
});
