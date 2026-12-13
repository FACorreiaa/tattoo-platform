import { cleanup, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { TierDistribution } from "./TierDistribution.tsx";

const DISTRIBUTION = {
  tiers: [
    { tier: { rank: 1, name: "Bronze" }, count: 8 },
    { tier: { rank: 2, name: "Silver" }, count: 4 },
    { tier: { rank: 3, name: "Gold" }, count: 2 },
    { tier: { rank: 4, name: "Black" }, count: 0 },
  ],
  untiered: 11,
};

function Page(): ReactElement {
  return <TierDistribution studioSlug="demo" />;
}

function show(body: unknown): void {
  stubApi({ "GET /vip/distribution": json(200, body) });
  renderRoutes({ "/app/vip": Page }, "/app/vip");
}

describe(TierDistribution, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("draws each tier's bar in proportion to its count, the largest full width", async () => {
    expect.assertions(4);

    show(DISTRIBUTION);
    await screen.findByRole("table");
    const bars = screen.getAllByTestId("tier-bar");

    expect(bars.map((bar) => bar.style.width)).toStrictEqual(["100%", "50%", "25%", "0%"]);
    expect(bars.map((bar) => bar.closest("[aria-hidden='true']") === null)).toStrictEqual([false, false, false, false]);
    expect(bars.map((bar) => /bg-tier-\w+/u.exec(bar.className)?.[0])).toStrictEqual([
      "bg-tier-bronze",
      "bg-tier-silver",
      "bg-tier-gold",
      "bg-tier-black",
    ]);
    expect(bars[3]?.className).toContain("border-line-strong");
  });

  it("puts the same counts, and the clients with no tier, in a table", async () => {
    expect.assertions(1);

    show(DISTRIBUTION);
    const table = await screen.findByRole("table", { name: m.distribution_caption() });
    const rows = within(table)
      .getAllByRole("row")
      .slice(1)
      .map((row) => [...row.querySelectorAll("th, td")].map((cell) => cell.textContent));

    expect(rows).toStrictEqual([
      ["Bronze", "8"],
      ["Silver", "4"],
      ["Gold", "2"],
      ["Black", "0"],
      [m.distribution_untiered(), "11"],
    ]);
  });

  it("draws no bar wider than nothing when nobody holds a tier", async () => {
    expect.assertions(1);

    show({ tiers: DISTRIBUTION.tiers.map(({ tier }) => ({ tier, count: 0 })), untiered: 3 });
    await screen.findByRole("table");

    expect(screen.getAllByTestId("tier-bar").map((bar) => bar.style.width)).toStrictEqual(["0%", "0%", "0%", "0%"]);
  });
});
