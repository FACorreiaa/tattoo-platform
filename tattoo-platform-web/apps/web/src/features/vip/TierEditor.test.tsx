import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { TierEditor } from "./TierEditor.tsx";

const TIERS = {
  items: [
    { id: "30000000-0000-4000-8000-000000000001", rank: 1, name: "Bronze", minScore: 50, discountPct: 0, perks: "" },
    { id: "30000000-0000-4000-8000-000000000002", rank: 2, name: "Silver", minScore: 150, discountPct: 5, perks: "" },
    {
      id: "30000000-0000-4000-8000-000000000003",
      rank: 3,
      name: "Gold",
      minScore: 350,
      discountPct: 10,
      perks: "Prioridade na agenda",
    },
  ],
  total: 3,
};
const PUT = "PUT /vip/tiers";

function Page(): ReactElement {
  return <TierEditor studioSlug="demo" />;
}

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi({ "GET /vip/tiers": json(200, TIERS), ...routes });
  renderRoutes({ "/app/vip": Page }, "/app/vip");
  return seen;
}

function row(rank: number): HTMLElement {
  return screen.getByRole("group", { name: m.tiers_row_legend({ rank: String(rank) }) });
}

describe(TierEditor, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("saves the rows as ranks 1 to n", async () => {
    expect.assertions(2);

    const seen = show({ [PUT]: json(200, TIERS) });
    await screen.findByRole("group", { name: m.tiers_row_legend({ rank: "3" }) });
    fireEvent.change(within(row(2)).getByLabelText(m.tiers_discount_label()), { target: { value: "7" } });
    fireEvent.click(screen.getByRole("button", { name: m.tiers_save() }));

    await expect(screen.findByText(m.tiers_saved())).resolves.toBeDefined();
    expect(seen.find(({ key }) => key === PUT)?.body).toStrictEqual({
      tiers: [
        { rank: 1, name: "Bronze", minScore: 50, discountPct: 0, perks: "" },
        { rank: 2, name: "Silver", minScore: 150, discountPct: 7, perks: "" },
        { rank: 3, name: "Gold", minScore: 350, discountPct: 10, perks: "Prioridade na agenda" },
      ],
    });
  });

  it("adds up to four rows and removes one", async () => {
    expect.assertions(3);

    show({});
    const add = await screen.findByRole("button", { name: m.tiers_add() });
    fireEvent.click(add);

    expect(screen.getByRole("group", { name: m.tiers_row_legend({ rank: "4" }) })).toBeDefined();
    expect(add.hasAttribute("disabled")).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: m.tiers_remove({ rank: "4" }) }));

    expect(screen.queryByRole("group", { name: m.tiers_row_legend({ rank: "4" }) })).toBeNull();
  });

  it("shows a minimum that does not rise at its row, and asks nothing", async () => {
    expect.assertions(2);

    const seen = show({ [PUT]: json(200, TIERS) });
    await screen.findByRole("group", { name: m.tiers_row_legend({ rank: "2" }) });
    fireEvent.change(within(row(2)).getByLabelText(m.tiers_min_label()), { target: { value: "40" } });
    fireEvent.click(screen.getByRole("button", { name: m.tiers_save() }));

    expect(within(row(2)).getByText(m.tiers_min_rising({ min: "50" }))).toBeDefined();
    expect(seen.filter(({ key }) => key === PUT)).toHaveLength(0);
  });

  it("says invalid_tiers when the API refuses what the form let through", async () => {
    expect.assertions(1);

    show({ [PUT]: json(422, { code: "invalid_tiers", message: "bad" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.tiers_save() }));

    await expect(screen.findByText(m.invalid_tiers())).resolves.toBeDefined();
  });
});
