import { describe, expect, it } from "vite-plus/test";

import { BUSY, BUSY_MONTHS, QUIET, QUIET_MONTHS } from "./overviewFixtures.ts";
import { hasActivity, monthRows, STATUS_SERIES } from "./statusChartData.ts";

describe(monthRows, () => {
  it("keeps the API's order, oldest month first, with each status count and their total", () => {
    expect.assertions(3);

    const rows = monthRows(BUSY_MONTHS, "pt-PT");

    expect(rows.map((row) => row.month)).toStrictEqual(BUSY_MONTHS.map((month) => month.month));
    expect(rows.at(-1)).toMatchObject({ month: "2026-12", new: 0, active: 12, fading: 3, lost: 1, total: 16 });
    expect(rows.at(-2)).toMatchObject({ new: 1, active: 2, fading: 0, lost: 0, total: 3 });
  });

  it("names each month in the given locale, short for the axis and in full for the table", () => {
    expect.assertions(4);

    const portuguese = monthRows(BUSY_MONTHS, "pt-PT").at(-1);
    const english = monthRows(BUSY_MONTHS, "en").at(-1);

    expect(portuguese?.name).toBe("dezembro de 2026");
    expect(english?.name).toBe("December 2026");
    expect(english?.label).toBe("Dec");
    expect(portuguese?.label.toLowerCase().startsWith("dez")).toBe(true);
  });

  it("reads the month from its parts, so no time zone moves January into December", () => {
    expect.assertions(1);

    const [january] = monthRows(QUIET_MONTHS, "en");

    expect(january?.name).toBe("January 2026");
  });

  it("shows a month it cannot read as the API sent it, never as an invalid date", () => {
    expect.assertions(1);

    const [row] = monthRows([{ month: "soon", new: 1, active: 0, fading: 0, lost: 0 }], "en");

    expect(row).toMatchObject({ label: "soon", name: "soon", total: 1 });
  });
});

describe("the status series", () => {
  it("stacks in the order a client moves through: new, active, fading, lost", () => {
    expect.assertions(1);
    expect(STATUS_SERIES).toStrictEqual(["new", "active", "fading", "lost"]);
  });
});

describe(hasActivity, () => {
  it("is false for twelve zero months with nothing viewed: the API always sends twelve months", () => {
    expect.assertions(1);
    expect(hasActivity(QUIET)).toBe(false);
  });

  it("is true once a month counts a client", () => {
    expect.assertions(1);
    expect(hasActivity({ ...QUIET, months: BUSY_MONTHS })).toBe(true);
  });

  it("is true when only anonymous visitors viewed a style or a post", () => {
    expect.assertions(2);
    expect(hasActivity({ ...QUIET, topStyles: BUSY.topStyles })).toBe(true);
    expect(hasActivity({ ...QUIET, topPosts: BUSY.topPosts })).toBe(true);
  });
});
