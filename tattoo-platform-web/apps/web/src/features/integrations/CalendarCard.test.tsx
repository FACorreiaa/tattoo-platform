import { cleanup, screen, waitFor, within } from "@testing-library/react";
import type { Mock } from "vite-plus/test";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { CALENDAR_OFF, OTHER, OWN } from "@/features/agenda/agendaFixtures.ts";
import { bodies, plain, press } from "@/features/agenda/agendaHarness.ts";
import { ARTISTS, choose, panel, pinClock, READ_AGENDA } from "@/features/agenda/settingsHarness.ts";
import { m } from "@/paraglide/messages.js";
import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import { json, onceThen } from "@/testing/stubApi.ts";

import { CalendarCard } from "./CalendarCard.tsx";
import {
  AFTER_RETRY,
  box,
  BROKEN,
  card,
  CONNECTED,
  failingFirst,
  heading,
  MAIN,
  openCard,
  PRIVATE,
  READ_CALENDAR,
  READ_LIST,
} from "./calendarHarness.ts";

const POLL_MS = 5000;

/** Runs the timer of that length now, instead of waiting: the card's is the only one. */
function runTimer(timers: Mock<typeof setInterval>, length: number): void {
  const [run] = timers.mock.calls.findLast(([, wait]) => wait === length) ?? [];
  if (typeof run === "function") {
    run();
  }
}

function calendarHeading(): HTMLElement | null {
  return screen.queryByRole("heading", { name: m.calendar_title() });
}

describe(CalendarCard, () => {
  beforeEach(() => {
    pinClock();
    setHostZone("America/New_York");
  });

  afterEach(() => {
    cleanup();
    restoreHostZone();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("whose it is", () => {
    it("shows nothing at all where there is no calendar to connect to", async () => {
      expect.hasAssertions();

      const { seen } = openCard(CALENDAR_OFF);
      await panel("Leonor Vaz");
      await waitFor(() => {
        expect(bodies(seen, READ_CALENDAR)).toHaveLength(1);
      });
      await screen.findByText(m.agenda_time_off_add_title());

      expect(calendarHeading()).toBeNull();
      expect(screen.queryByText(/Google/u)).toBeNull();
      expect(bodies(seen, READ_LIST)).toStrictEqual([]);
    });

    it.each([
      ["assistant", m.agenda_settings_read_only()],
      ["guest", m.forbidden_for_guest()],
    ] as const)("shows nothing to a %s, and asks nothing about it", async (role, loaded) => {
      expect.assertions(2);

      const { seen } = openCard(CONNECTED, { role });
      await screen.findByText(loaded);

      expect(calendarHeading()).toBeNull();
      expect(seen.filter(({ key }) => key.includes("/agenda/calendar"))).toStrictEqual([]);
    });

    it("is after the owner's own hours, and not with another artist's", async () => {
      expect.assertions(3);

      openCard(CONNECTED, { role: "owner", routes: { [ARTISTS]: json(200, { items: [OTHER, OWN] }) } });
      const own = await panel("Leonor Vaz");
      await within(own).findByRole("heading", { name: m.calendar_title() });
      const order = within(own)
        .getAllByRole("heading", { level: 3 })
        .map(({ textContent }) => textContent);

      expect(order.indexOf(m.calendar_title())).toBeLessThan(order.indexOf(m.agenda_time_off()));
      expect(order).toContain(m.agenda_time_off());

      await choose(OTHER.userId);
      await panel(OTHER.email);

      expect(calendarHeading()).toBeNull();
    });

    it("says that the connection could not be read, and reads it again", async () => {
      expect.assertions(2);

      openCard(CONNECTED, { routes: { [READ_CALENDAR]: failingFirst(json(500, {}), json(200, CONNECTED)) } });

      await expect(screen.findByText(m.calendar_failed(), {}, AFTER_RETRY)).resolves.toBeDefined();

      press(m.common_retry());

      await expect(screen.findByText(m.calendar_account({ account: MAIN.id }))).resolves.toBeDefined();
    });
  });

  describe("connected", () => {
    it("says which account, and when it was last read, at the studio's hour", async () => {
      expect.assertions(3);

      openCard(CONNECTED);

      await expect(screen.findByText(m.calendar_account({ account: MAIN.id }))).resolves.toBeDefined();

      const read = await screen.findByText(/^Última leitura/u);

      expect(plain(read.textContent)).toBe("Última leitura: 4 de janeiro às 11:05.");
      expect(screen.queryByText(m.calendar_making())).toBeNull();
    });

    it("says so when the account is not known, and when nothing was read yet", async () => {
      expect.assertions(2);

      const { accountLabel: _account, lastReadAt: _read, ...fresh } = CONNECTED;
      openCard(fresh);

      await expect(screen.findByText(m.calendar_account_unknown())).resolves.toBeDefined();
      await expect(screen.findByText(m.calendar_never_read())).resolves.toBeDefined();
    });

    it("says that no calendar counts when none is chosen, and not that one is still to be read", async () => {
      expect.assertions(2);

      const { lastReadAt: _read, ...unread } = CONNECTED;
      openCard(unread, { routes: { [READ_LIST]: json(200, { items: [{ ...MAIN, selected: false }, PRIVATE] }) } });

      await expect(screen.findByText(m.calendar_none_chosen())).resolves.toBeDefined();
      expect(screen.queryByText(m.calendar_never_read())).toBeNull();
    });

    it("says that the calendar is being made, not that it failed, and sees by itself when it is there", async () => {
      expect.hasAssertions();

      const making = json(200, { ...CONNECTED, calendarReady: false });
      const tick = vi.spyOn(globalThis, "setInterval");
      openCard(CONNECTED, { routes: { [READ_CALENDAR]: onceThen(making, json(200, CONNECTED)) } });

      await expect(screen.findByText(m.calendar_making())).resolves.toBeDefined();
      expect(within(await card()).queryByRole("alert")).toBeNull();

      runTimer(tick, POLL_MS);
      await waitFor(() => {
        expect(screen.queryByText(m.calendar_making())).toBeNull();
      });
      tick.mockRestore();
    });
  });

  describe("a permission left out", () => {
    it("says that sessions do not go to Google, and offers to connect again", async () => {
      expect.assertions(4);

      openCard({ ...CONNECTED, canWrite: false, calendarReady: false });

      await expect(screen.findByText(m.calendar_no_write())).resolves.toBeDefined();
      expect(screen.getByRole("button", { name: m.calendar_reconnect() })).toBeDefined();
      // It will never be made, so it is not on its way.
      expect(screen.queryByText(m.calendar_making())).toBeNull();
      expect(screen.queryByText(m.calendar_no_read())).toBeNull();
    });

    it("says that busy times are not read, and asks for no calendars to choose from", async () => {
      expect.assertions(5);

      const { lastReadAt: _read, ...unread } = CONNECTED;
      const { seen } = openCard({ ...unread, canReadBusy: false });

      await expect(screen.findByText(m.calendar_no_read())).resolves.toBeDefined();
      expect(screen.queryByText(m.calendar_no_write())).toBeNull();
      expect(screen.queryByText(m.calendar_never_read())).toBeNull();
      expect(screen.queryByText(m.calendar_choice())).toBeNull();
      expect(bodies(seen, READ_LIST)).toStrictEqual([]);
    });
  });

  describe("when Google ended the access", () => {
    it("says what stopped and what still counts, and offers to connect again or to disconnect", async () => {
      expect.assertions(5);

      openCard(BROKEN);

      await expect(screen.findByText(m.calendar_broken())).resolves.toBeDefined();
      expect(screen.getByText(m.calendar_broken_body())).toBeDefined();
      expect(screen.getByText(m.calendar_account_broken({ account: MAIN.id }))).toBeDefined();
      expect(screen.getByRole("button", { name: m.calendar_reconnect() })).toBeDefined();
      expect(screen.getByRole("button", { name: m.calendar_disconnect() })).toBeDefined();
    });

    it("does not ask Google for the calendars", async () => {
      expect.assertions(1);

      const { seen } = openCard(BROKEN);
      await screen.findByText(m.calendar_broken());

      expect(bodies(seen, READ_LIST)).toStrictEqual([]);
    });
  });

  it("takes its last reading's hour from the agenda, and leaves it out while that is not there", async () => {
    expect.assertions(2);

    openCard(CONNECTED, { routes: { [READ_AGENDA]: json(500, {}) } });
    await box("Principal");

    expect(screen.queryByText(/^Última leitura/u)).toBeNull();
    expect(heading()).toBeDefined();
  });
});
