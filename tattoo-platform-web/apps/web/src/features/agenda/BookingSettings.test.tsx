import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { held, json, onceThen } from "@/testing/stubApi.ts";

import { FLASH, LONG, OTHER, OWN, SETTINGS } from "./agendaFixtures.ts";
import { bodies, errorOf, hintOf, press } from "./agendaHarness.ts";
import { BookingSettings } from "./BookingSettings.tsx";
import { ARTISTS, pinClock, READ_LIMITS, READ_SERVICES, SAVE_LIMITS, show } from "./settingsHarness.ts";

const CLOSED = { ...SETTINGS, bookingEnabled: false };
const NO_SERVICE = { [READ_SERVICES]: json(200, { items: [LONG, { ...FLASH, archived: true }] }) };

function openBox(): Promise<HTMLElement> {
  return screen.findByRole("checkbox", { name: m.agenda_booking_open_label() });
}

function artists(patch: Partial<typeof OWN>): Record<string, ReturnType<typeof json>> {
  return { [ARTISTS]: json(200, { items: [OTHER, { ...OWN, ...patch }] }) };
}

/** What is said to be missing. */
function gaps(): (string | null)[] {
  const title = screen.queryByText(m.agenda_booking_gap_title());
  return title?.parentElement === undefined || title.parentElement === null
    ? []
    : within(title.parentElement)
        .getAllByRole("listitem")
        .map(({ textContent }) => textContent);
}

describe(BookingSettings, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("opens online booking, over what another tab saved meanwhile", async () => {
    expect.assertions(3);

    let current = CLOSED;
    const stored = { ...SETTINGS, horizonDays: 30 };
    const seen = show("owner", { [READ_LIMITS]: () => Response.json(current), [SAVE_LIMITS]: json(200, stored) });
    fireEvent.click(await openBox());
    // In another tab, after this page was read.
    current = { ...CLOSED, horizonDays: 30 };
    press(m.agenda_booking_save());

    await expect(screen.findByText(m.agenda_booking_saved())).resolves.toBeDefined();
    expect(bodies(seen, SAVE_LIMITS)).toStrictEqual([stored]);
    expect(screen.getByLabelText(m.agenda_horizon_label())).toHaveProperty("value", "30");
  });

  it("does not send back another tab's old limit, when typing went on while a save was on its way", async () => {
    expect.hasAssertions();

    const first = { ...SETTINGS, horizonDays: 30, minNoticeHours: 48 };
    const waiting = held();
    let current = SETTINGS;
    const seen = show("owner", {
      [READ_LIMITS]: () => Response.json(current),
      [SAVE_LIMITS]: onceThen(waiting.handler, json(200, { ...first, bookingEnabled: false })),
    });
    fireEvent.change(await screen.findByLabelText(m.agenda_notice_label()), { target: { value: "48" } });
    press(m.agenda_booking_save());
    fireEvent.click(await openBox());
    current = first;
    waiting.release(Response.json(first));
    await waitFor(() => {
      expect(screen.getByLabelText(m.agenda_horizon_label())).toHaveProperty("value", "30");
    });
    press(m.agenda_booking_save());
    await screen.findByText(m.agenda_booking_saved());

    expect(bodies(seen, SAVE_LIMITS)[1]).toStrictEqual({ ...first, bookingEnabled: false });
  });

  it("says that a notice under 3 hours counts as 3", async () => {
    expect.assertions(2);

    show("owner");
    const notice = await screen.findByLabelText(m.agenda_notice_label());

    expect(hintOf(notice)).toBe(m.agenda_notice_hint());
    expect(m.agenda_notice_hint()).toMatch(/3/u);
  });

  describe("when nobody could book", () => {
    it.each([
      ["nobody takes bookings", artists({ bookableOnline: false }), [m.agenda_booking_gap_artist]],
      ["who does has no name", artists({ displayName: OTHER.displayName }), [m.agenda_booking_gap_artist]],
      ["who does has no hours", artists({ rules: [] }), [m.agenda_booking_gap_artist]],
      ["no service can be booked", NO_SERVICE, [m.agenda_booking_gap_service]],
      [
        "neither is there",
        { ...artists({ rules: [] }), ...NO_SERVICE },
        [m.agenda_booking_gap_artist, m.agenda_booking_gap_service],
      ],
      ["both are there", {}, []],
    ])("says what is missing: %s", async (_what, routes, missing) => {
      expect.hasAssertions();

      show("owner", routes);
      await openBox();

      await waitFor(() => {
        expect(gaps()).toStrictEqual(missing.map((say) => say()));
      });
    });

    it("says it as soon as the switch is ticked, and not while booking is closed", async () => {
      expect.assertions(2);

      show("owner", { ...artists({ rules: [] }), [READ_LIMITS]: json(200, CLOSED) });
      const box = await openBox();

      expect(gaps()).toStrictEqual([]);

      fireEvent.click(box);

      expect(gaps()).toStrictEqual([m.agenda_booking_gap_artist()]);
    });
  });

  describe("the limits", () => {
    it("says only that the last save failed, when an earlier one did not", async () => {
      expect.assertions(3);

      show("owner", { [SAVE_LIMITS]: onceThen(json(200, SETTINGS), json(500, {})) });
      await screen.findByLabelText(m.agenda_notice_label());
      press(m.agenda_booking_save());

      await expect(screen.findByText(m.agenda_booking_saved())).resolves.toBeDefined();

      press(m.agenda_booking_save());

      await expect(screen.findByText(m.agenda_save_failed())).resolves.toBeDefined();
      expect(screen.queryByText(m.agenda_booking_saved())).toBeNull();
    });

    it("saves both, with the switch as it was", async () => {
      expect.assertions(2);

      const seen = show("owner", { [SAVE_LIMITS]: json(200, { ...SETTINGS, minNoticeHours: 48 }) });
      fireEvent.change(await screen.findByLabelText(m.agenda_notice_label()), { target: { value: "48" } });
      press(m.agenda_booking_save());

      await expect(screen.findByText(m.agenda_booking_saved())).resolves.toBeDefined();
      expect(bodies(seen, SAVE_LIMITS)).toStrictEqual([{ bookingEnabled: true, minNoticeHours: 48, horizonDays: 60 }]);
    });

    it.each([
      [m.agenda_notice_label(), "337", m.agenda_error_notice()],
      [m.agenda_notice_label(), "1,5", m.agenda_error_notice()],
      [m.agenda_horizon_label(), "6", m.agenda_error_horizon()],
      [m.agenda_horizon_label(), "91", m.agenda_error_horizon()],
    ])("refuses %s of %j without asking the API", async (label, value, message) => {
      expect.hasAssertions();

      const seen = show("owner");
      fireEvent.change(await screen.findByLabelText(label), { target: { value } });
      press(m.agenda_booking_save());

      await waitFor(() => {
        expect(errorOf(screen.getByLabelText(label))).toBe(message);
      });

      expect(bodies(seen, SAVE_LIMITS)).toStrictEqual([]);
    });

    it.each([
      ["invalid_min_notice", m.agenda_notice_label(), m.agenda_error_notice()],
      ["invalid_horizon", m.agenda_horizon_label(), m.agenda_error_horizon()],
    ])("puts the API's refusal on its field (%s)", async (code, label, message) => {
      expect.hasAssertions();

      show("owner", { [SAVE_LIMITS]: json(422, { code, message: code }) });
      await screen.findByLabelText(label);
      press(m.agenda_booking_save());

      await waitFor(() => {
        expect(errorOf(screen.getByLabelText(label))).toBe(message);
      });
    });
  });
});
