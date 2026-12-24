import { act, cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { OTHER } from "@/features/agenda/agendaFixtures.ts";
import { bodies } from "@/features/agenda/agendaHarness.ts";
import { panel, pinClock } from "@/features/agenda/settingsHarness.ts";
import { m } from "@/paraglide/messages.js";
import { gated, json, onceThen } from "@/testing/stubApi.ts";

import { CalendarCard } from "./CalendarCard.tsx";
import { box, card, CONNECTED, MAIN, READ_CALENDAR, READ_LIST } from "./calendarHarness.ts";
import { ME, openInConsole, queryClient } from "./consoleHarness.ts";

const HERS = { ...MAIN, name: "Da Leonor" };
const HIS = { ...MAIN, id: "rui@example.test", name: "Do Rui" };

describe(CalendarCard, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    queryClient.clear();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("shows nobody the connection of who was signed in before them in the same tab", async () => {
    expect.hasAssertions();

    const his = gated(json(200, { ...CONNECTED, accountLabel: HIS.id }));
    const hisList = gated(json(200, { items: [HIS] }));
    const seen = openInConsole({
      "GET /me": onceThen(json(200, ME), json(200, { ...ME, email: OTHER.email })),
      [READ_CALENDAR]: onceThen(json(200, CONNECTED), his.handler),
      [READ_LIST]: onceThen(json(200, { items: [HERS] }), hisList.handler),
    });
    await screen.findByText(m.calendar_account({ account: MAIN.id }));
    await box(HERS.name);

    // Another tab signed in as someone else, and this one finds out.
    act(() => {
      void queryClient.invalidateQueries({ queryKey: ["me"] });
    });
    await panel(OTHER.email);

    // Neither before his is read, nor while his calendars are not there yet.
    expect(screen.queryByText(m.calendar_account({ account: MAIN.id }))).toBeNull();

    await waitFor(() => {
      expect(bodies(seen, READ_CALENDAR)).toHaveLength(2);
    });
    his.open();
    await card();

    expect(screen.getByText(m.calendar_account({ account: HIS.id }))).toBeDefined();
    expect(screen.queryByRole("checkbox", { name: HERS.name })).toBeNull();

    hisList.open();

    await expect(box(HIS.name)).resolves.toBeDefined();
  });
});
