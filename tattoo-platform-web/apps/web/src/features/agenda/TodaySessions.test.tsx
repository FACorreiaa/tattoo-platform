import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import { json } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { plain, rangeOf } from "./agendaHarness.ts";
import { answering, openAgenda, READ_AGENDA } from "./agendaPagesHarness.ts";
import { DAY_MS, pinClock } from "./settingsHarness.ts";
import { TodaySessions } from "./TodaySessions.tsx";

describe(TodaySessions, () => {
  beforeEach(() => {
    pinClock();
    setHostZone("Europe/Madrid");
  });

  afterEach(() => {
    cleanup();
    restoreHostZone();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("lists the sessions of the studio's day, one that waits for its outcome too", async () => {
    expect.assertions(4);

    const over = session({ id: "over", startsAt: "2027-01-04T07:00:00Z", endsAt: "2027-01-04T08:00:00Z" });
    const routes = answering({ appointments: [over, session()], needsOutcome: [over] });
    const { seen } = openAgenda("/app", { routes });
    const today = await screen.findByRole("region", { name: m.agenda_today_title() });
    const items = await within(today).findAllByRole("listitem");

    expect(items).toHaveLength(2);
    expect(plain(items[0]?.textContent)).toContain("08:00 – 09:00Rita Visitante");
    expect(rangeOf(seen[0]?.query)).toBe(DAY_MS);
    expect(within(today).getByRole("link", { name: m.agenda_open() }).getAttribute("href")).toBe("/app/agenda");
  });

  it("says in one line that there are none", async () => {
    expect.assertions(1);

    openAgenda("/app");

    await expect(screen.findByText(m.agenda_today_none())).resolves.toBeDefined();
  });

  it("says that they could not be read, and not that there are none", async () => {
    expect.assertions(2);

    openAgenda("/app", { routes: { [READ_AGENDA]: json(422, { code: "x", message: "x" }) } });

    await expect(screen.findByText(m.agenda_days_failed())).resolves.toBeDefined();
    expect(screen.queryByText(m.agenda_today_none())).toBeNull();
  });
});
