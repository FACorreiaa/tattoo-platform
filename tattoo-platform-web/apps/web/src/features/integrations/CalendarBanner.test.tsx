import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { bodies } from "@/features/agenda/agendaHarness.ts";
import { openAgenda } from "@/features/agenda/agendaPagesHarness.ts";
import { pinClock } from "@/features/agenda/settingsHarness.ts";
import { m } from "@/paraglide/messages.js";
import { held, json } from "@/testing/stubApi.ts";

import { CalendarBanner } from "./CalendarBanner.tsx";
import { BROKEN, CONNECTED, NOT_CONNECTED, READ_CALENDAR } from "./calendarHarness.ts";

describe(CalendarBanner, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it.each(["owner", "artist"] as const)("tells the %s whose calendar broke, with the way to the card", async (role) => {
    expect.assertions(2);

    openAgenda("/app/agenda", { role, routes: { [READ_CALENDAR]: json(200, BROKEN) } });

    await expect(screen.findByText(m.calendar_banner())).resolves.toBeDefined();
    expect(screen.getByRole("link", { name: m.calendar_reconnect() }).getAttribute("href")).toBe(
      "/app/agenda/settings#agenda-calendar",
    );
  });

  it.each([
    ["it is connected", json(200, CONNECTED)],
    ["nothing is", json(200, NOT_CONNECTED)],
    ["it cannot be read", json(500, {})],
    ["it is still being read", held().handler],
  ])("says nothing while %s, and the week is there", async (_when, answer) => {
    expect.hasAssertions();

    const { seen } = openAgenda("/app/agenda", { role: "artist", routes: { [READ_CALENDAR]: answer } });
    await screen.findByText(m.agenda_week_empty());
    await waitFor(() => {
      expect(bodies(seen, READ_CALENDAR)).toHaveLength(1);
    });

    expect(screen.queryByText(m.calendar_banner())).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("is not for an assistant, and nothing is asked", async () => {
    expect.assertions(2);

    const { seen } = openAgenda("/app/agenda", { role: "assistant", routes: { [READ_CALENDAR]: json(200, BROKEN) } });
    await screen.findByText(m.agenda_week_empty());

    expect(screen.queryByText(m.calendar_banner())).toBeNull();
    expect(bodies(seen, READ_CALENDAR)).toStrictEqual([]);
  });
});
