import { describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { staleText } from "./staleText.ts";

describe(staleText, () => {
  const NOW = Date.parse("2026-12-19T15:00:00");

  it("says nothing for a run today, and the day and time of an earlier one", () => {
    expect.assertions(2);

    const today = staleText("2026-12-19T03:05:00", NOW);
    const earlier = staleText("2026-12-17T03:05:00", NOW);

    expect(today).toBeUndefined();
    expect(earlier).toBe(m.insights_updated_on({ day: "17 de dezembro", time: "03:05" }));
  });

  it("says the statuses were never worked out for a null", () => {
    expect.assertions(1);
    // oxlint-disable-next-line unicorn/no-null -- the API's own value before the job has run
    expect(staleText(null, NOW)).toBe(m.insights_not_computed());
  });
});
