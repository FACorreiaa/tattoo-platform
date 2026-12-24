import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { setLocale } from "@/features/i18n/locale.ts";
import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import type { Routes } from "@/testing/stubApi.ts";
import { json, pause } from "@/testing/stubApi.ts";

import { NEW, openHome, PROFILE, READY, REFUSAL } from "./homeHarness.ts";
import { SetupChecklist } from "./SetupChecklist.tsx";

const SETTLE_MS = 100;
/** The checklist comes in a chunk of its own, slow the first time on a busy machine. */
const CHUNK = { timeout: 5000 };

async function steps(): Promise<[string | null, string | null][]> {
  const list = await screen.findByRole("region", { name: m.setup_title() }, CHUNK);
  return within(list)
    .getAllByRole("link")
    .map((link) => [link.textContent, link.getAttribute("href")]);
}

describe(SetupChecklist, () => {
  beforeEach(() => {
    setLocale("pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("gives a new studio's owner what is left, each with the way to it", async () => {
    expect.assertions(2);

    openHome("owner", NEW);

    await expect(steps()).resolves.toStrictEqual([
      [m.setup_cover(), "/app/studio"],
      [m.setup_logo(), "/app/studio"],
      [m.setup_bio(), "/app/studio"],
      [m.setup_posts({ count: "2" }), "/app/portfolio"],
      [m.setup_service(), "/app/services"],
      [m.setup_privacy(), "/app/studio"],
    ]);
    expect(screen.getByText(m.setup_progress({ done: "0", total: "6" }))).toBeDefined();
  });

  it("leaves out what is done", async () => {
    expect.assertions(2);

    openHome("owner", { ...READY, "GET /studio/profile": json(200, { ...PROFILE, cover: undefined }) });

    await expect(steps()).resolves.toStrictEqual([[m.setup_cover(), "/app/studio"]]);
    expect(screen.getByText(m.setup_progress({ done: "5", total: "6" }))).toBeDefined();
  });

  it.each<[string, MemberRole, Routes]>([
    ["everything is done", "owner", READY],
    ["one of the answers does not come", "owner", { ...NEW, "GET /intake/rules": REFUSAL }],
  ])("is not there when %s", async (_when, role, routes) => {
    expect.assertions(1);

    openHome(role, routes);
    await screen.findByRole("heading", { level: 2, name: m.home_recent_title() });
    await pause(SETTLE_MS);

    expect(screen.queryByRole("region", { name: m.setup_title() })).toBeNull();
  });

  it("is the owner's alone: nobody else is asked for it, or asks for it", async () => {
    expect.assertions(2);

    const { seen } = openHome("artist", NEW);
    await screen.findByRole("heading", { level: 2, name: m.home_recent_title() });
    await pause(SETTLE_MS);

    expect(screen.queryByRole("region", { name: m.setup_title() })).toBeNull();
    expect(seen.map(({ key }) => key)).not.toContain("GET /intake/rules");
  });
});
