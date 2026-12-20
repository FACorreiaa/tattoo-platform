import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { BUSY_MONTHS, QUIET_MONTHS } from "./overviewFixtures.ts";
import { StatusChart, StatusValue } from "./StatusChart.tsx";
import { monthRows, STATUS_CHART_CONFIG } from "./statusChartData.ts";

/** A theme-contract variable and nothing else: what `ChartStyle` may write into its `<style>`. */
const CONTRACT_COLOUR = /^var\(--chart-[1-5]\)$/u;
/** The counts above zero in `BUSY_MONTHS`: one bar segment each. */
const SEGMENTS = 6;

function bars(container: HTMLElement): number {
  return container.querySelectorAll(".recharts-bar-rectangle path").length;
}

describe(StatusChart, () => {
  // happy-dom has a `ResizeObserver` but lays nothing out, so Recharts would measure 0 × 0 and draw
  // nothing. Without one it keeps the chart's `initialDimension` (320 × 200), as it does in jsdom.
  beforeEach(() => {
    vi.stubGlobal("ResizeObserver", undefined);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("draws one bar segment for every count above zero", () => {
    expect.assertions(2);

    const { container } = render(<StatusChart rows={monthRows(BUSY_MONTHS, "pt-PT")} />);

    expect(screen.getByRole("figure", { name: m.insights_chart_label() })).toBeDefined();
    expect(bars(container)).toBe(SEGMENTS);
  });

  it("draws no segment for twelve zero months, and still the axis and the legend", () => {
    expect.assertions(2);

    const { container } = render(<StatusChart rows={monthRows(QUIET_MONTHS, "pt-PT")} />);

    expect(bars(container)).toBe(0);
    expect(screen.getByRole("list", { name: m.insights_col_status() })).toBeDefined();
  });

  it("names the four statuses in words in the legend, in stacking order, so colour is never the only signal", () => {
    expect.assertions(1);

    render(<StatusChart rows={monthRows(BUSY_MONTHS, "pt-PT")} />);
    const legend = screen.getByRole("list", { name: m.insights_col_status() });

    expect(
      within(legend)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toStrictEqual([
      m.client_engagement_new(),
      m.client_engagement_active(),
      m.client_engagement_fading(),
      m.client_engagement_lost(),
    ]);
  });

  it("gives `ChartStyle` only constant theme-contract colours, under constant keys", () => {
    expect.assertions(3);

    const { container } = render(<StatusChart rows={monthRows(BUSY_MONTHS, "pt-PT")} />);
    const colours = Object.values(STATUS_CHART_CONFIG).map((series) => series.color);

    expect(Object.keys(STATUS_CHART_CONFIG)).toStrictEqual(["new", "active", "fading", "lost"]);
    expect(colours.every((colour) => CONTRACT_COLOUR.test(colour))).toBe(true);
    expect(container.querySelector("style")?.textContent).toContain("--color-new: var(--chart-4);");
  });
});

describe(StatusValue, () => {
  afterEach(cleanup);

  it("prints a tooltip's count in the app's locale, not the browser's, beside the status in words", () => {
    expect.assertions(3);

    const BIG = 12_345;
    const { container } = render(<StatusValue status="active" value={BIG} />);

    // happy-dom's browser locale is en-US ("12,345"); the app's base locale is pt-PT.
    expect(formatNumber(BIG)).not.toBe(BIG.toLocaleString("en-US"));
    expect(container.textContent).toContain(formatNumber(BIG));
    expect(screen.getByText(m.client_engagement_active())).toBeDefined();
  });
});
