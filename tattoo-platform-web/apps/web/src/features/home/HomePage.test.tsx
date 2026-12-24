import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { setLocale } from "@/features/i18n/locale.ts";
import { ME_QUERY_KEY } from "@/features/session/useMe.ts";
import { m } from "@/paraglide/messages.js";
import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import { json, pause } from "@/testing/stubApi.ts";

import { BUSY, MANY_TO_CLOSE, openHome, READY, REFUSAL } from "./homeHarness.ts";
import { HomePage } from "./HomePage.tsx";

const SETTLE_MS = 50;

/** Each figure of the strip as its link reads, label first. */
async function figures(): Promise<(string | null)[]> {
  const strip = await screen.findByRole("region", { name: m.agenda_today() });
  await waitFor(() => {
    if (within(strip).queryAllByRole("status").length > 0) {
      throw new Error("still loading");
    }
  });
  return within(strip)
    .getAllByRole("link")
    .map(({ textContent }) => textContent);
}

describe(HomePage, () => {
  beforeEach(() => {
    setLocale("pt-PT");
    // The studio's own: the agenda is then asked for once.
    setHostZone("Europe/Madrid");
  });

  afterEach(() => {
    cleanup();
    restoreHostZone();
    vi.unstubAllGlobals();
  });

  it("leads with what waits for the staff today, the booking requests too", async () => {
    expect.assertions(4);

    const { seen } = openHome("artist", BUSY);

    await expect(figures()).resolves.toStrictEqual([
      `${m.agenda_today_title()}2`,
      `${m.inbox_home_title()}7`,
      `${m.home_bookings()}1`,
      `${m.agenda_to_close()}3`,
    ]);

    const strip = screen.getByRole("region", { name: m.agenda_today() });

    expect(
      within(strip)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toStrictEqual(["/app/agenda", "/app/intakes", "/app/agenda", "/app/agenda"]);
    // One answer serves the strip, the sections under it and the menu's count.
    expect(seen.filter(({ key }) => key === "GET /agenda")).toHaveLength(1);
    expect(seen.filter(({ key }) => key === "GET /intakes")).toHaveLength(1);
  });

  it("never says 0 for a figure it could not read", async () => {
    expect.assertions(1);

    openHome("artist", { ...READY, "GET /agenda": REFUSAL });

    await expect(figures()).resolves.toStrictEqual([
      `${m.agenda_today_title()}—${m.home_figure_unknown()}`,
      `${m.inbox_home_title()}0`,
      `${m.home_bookings()}—${m.home_figure_unknown()}`,
      `${m.agenda_to_close()}—${m.home_figure_unknown()}`,
    ]);
  });

  it("does not claim to have counted every session to close when the API stops at 50", async () => {
    expect.assertions(1);

    openHome("artist", MANY_TO_CLOSE);
    const read = await figures();

    expect(read.at(-1)).toBe(`${m.agenda_to_close()}50+`);
  });

  it("leaves the client list to its own page, for staff", async () => {
    expect.assertions(2);

    const { seen } = openHome("artist", READY);
    await screen.findByRole("heading", { level: 2, name: m.home_recent_title() });
    await pause(SETTLE_MS);

    expect(screen.queryByRole("heading", { name: m.clients_title() })).toBeNull();
    expect(seen.filter(({ key }) => key === "GET /clients")).toStrictEqual([]);
  });

  it("shows a guest their posts and their own clients, and asks for nothing of the studio's", async () => {
    expect.assertions(3);

    const { seen } = openHome("guest", READY);
    await screen.findByRole("heading", { level: 2, name: m.clients_title() }, { timeout: 5000 });
    await pause(SETTLE_MS);

    expect(screen.getByRole("heading", { level: 2, name: m.home_recent_title() })).toBeDefined();
    expect(screen.queryByRole("region", { name: m.agenda_today() })).toBeNull();
    expect(new Set(seen.map(({ key }) => key))).toStrictEqual(new Set(["GET /posts", "GET /clients"]));
  });

  it("checks the session again when the posts say that it is lost", async () => {
    expect.assertions(1);

    const lost = json(401, { code: "unauthorized", message: "x" });
    const { queryClient } = openHome("artist", { ...READY, "GET /posts": lost });
    queryClient.setQueryData(ME_QUERY_KEY, { status: "signed-out" });

    await vi.waitUntil(() => queryClient.getQueryState(ME_QUERY_KEY)?.isInvalidated);

    expect(queryClient.getQueryState(ME_QUERY_KEY)?.isInvalidated).toBe(true);
  });
});
