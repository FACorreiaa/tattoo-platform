import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { openAgenda } from "./agendaPagesHarness.ts";
import { OPEN, toSend, VASCO } from "./remindersHarness.ts";
import { pinClock } from "./settingsHarness.ts";

// The queue's chunk does not arrive: a dropped connection, or a deploy that took the file away.
vi.mock(import("./ReminderQueue.tsx"), () => {
  throw new Error("no such chunk");
});

describe("the agenda without the queue of reminders", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("is still there, says what is missing, and has a way to try again with the queue open", async () => {
    expect.assertions(4);

    // The link is to the address of the page, which these tests' router does not write.
    globalThis.history.replaceState(undefined, "", OPEN);
    openAgenda(OPEN, { routes: toSend([VASCO]) });

    await expect(screen.findByText("Não foi possível carregar os lembretes.")).resolves.toBeDefined();
    expect(screen.getByRole("link", { name: m.common_reload() }).getAttribute("href")).toBe(OPEN);
    await expect(screen.findByText(m.agenda_week_empty())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.common_close() })).toBeDefined();
  });
});
