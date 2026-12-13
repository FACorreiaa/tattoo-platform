import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { Ranking } from "./Ranking.tsx";

const RANKING = "GET /vip/ranking";
const ANA_ID = "00000000-0000-4000-8000-000000000001";
const BEA_ID = "00000000-0000-4000-8000-000000000002";
const ACTIVE = {
  items: [
    {
      rank: 1,
      client: { id: ANA_ID, name: "Ana Sousa" },
      score: 410,
      tier: { rank: 3, name: "Gold" },
      lastActivity: "2026-12-01T10:00:00Z",
    },
    // oxlint-disable-next-line unicorn/no-null -- the API's own "none"
    { rank: 2, client: { id: BEA_ID, name: "Beatriz Lima" }, score: 0, tier: null, lastActivity: null },
  ],
  total: 2,
};
const TATTOOED = { items: [ACTIVE.items[0]], total: 1 };

/** Answers each view with its own list, so the rows show which view was asked for. */
const byView: Handler = (request) =>
  Response.json(new URL(request.url).searchParams.get("view") === "tattooed" ? TATTOOED : ACTIVE);

function rowOf(element: HTMLElement): HTMLElement {
  const row = element.closest("li");
  if (row === null) {
    throw new Error("not in a ranking row");
  }
  return row;
}

function Page(): ReactElement {
  return <Ranking studioSlug="demo" />;
}

function show(handler: Handler): ReturnType<typeof stubApi> {
  const seen = stubApi({ [RANKING]: handler });
  renderRoutes({ "/app/vip": Page }, "/app/vip");
  return seen;
}

describe(Ranking, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("lists the most active by default: rank, client link, badge and score", async () => {
    expect.assertions(5);

    const seen = show(byView);
    const link = await screen.findByRole("link", { name: "Ana Sousa" });
    const row = rowOf(link);

    expect(seen.map(({ query }) => query)).toStrictEqual(["?view=active"]);
    expect(link.getAttribute("href")).toBe(`/app/clients/${ANA_ID}`);
    expect(within(row).getByText("Gold")).toBeDefined();
    expect(screen.getByRole("radio", { name: m.vip_view_active() }).getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText(m.vip_no_activity())).toBeDefined();
  });

  it("asks for the tattooed view when the toggle switches to it", async () => {
    expect.assertions(3);

    const seen = show(byView);
    await screen.findByRole("link", { name: "Beatriz Lima" });
    fireEvent.click(screen.getByRole("radio", { name: m.vip_view_tattooed() }));

    await expect.poll(() => screen.queryByRole("link", { name: "Beatriz Lima" })).toBeNull();
    expect(seen.map(({ query }) => query)).toStrictEqual(["?view=active", "?view=tattooed"]);
    expect(screen.getByRole("radio", { name: m.vip_view_tattooed() }).getAttribute("aria-checked")).toBe("true");
  });

  it("says a guest has no access, from the API's refusal", async () => {
    expect.assertions(1);

    show(json(403, { code: "forbidden_for_guest", message: "staff only" }));

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
  });
});
