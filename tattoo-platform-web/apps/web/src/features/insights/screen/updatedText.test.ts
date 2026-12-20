import { describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { updatedText } from "./updatedText.ts";

describe(updatedText, () => {
  const NOW = Date.parse("2026-12-19T15:00:00");

  it("says the time alone for a run today, and the day too for an earlier one", () => {
    expect.assertions(2);

    const today = updatedText("2026-12-19T03:05:00", NOW);
    const earlier = updatedText("2026-12-17T03:05:00", NOW);

    expect(today).toBe(m.insights_updated({ time: "03:05" }));
    expect(earlier).toBe(m.insights_updated_on({ day: "17 de dezembro", time: "03:05" }));
  });

  it("says the statuses were never worked out for a null", () => {
    expect.assertions(1);
    // oxlint-disable-next-line unicorn/no-null -- the API's own value before the job has run
    expect(updatedText(null, NOW)).toBe(m.insights_not_computed());
  });
});
