import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, onceThen } from "@/testing/stubApi.ts";

import { OTHER, SETTINGS } from "./agendaFixtures.ts";
import { bodies, errorOf, plain, press } from "./agendaHarness.ts";
import { AgendaSettingsPage } from "./AgendaSettingsPage.tsx";
import { READ_LIMITS, SAVE_LIMITS, pinClock, show, panel, choose, ONLY_OWN, when } from "./settingsHarness.ts";

function buttonsIn(region: HTMLElement): (string | null)[] {
  return within(region)
    .queryAllByRole("button")
    .map(({ textContent }) => textContent);
}

describe(AgendaSettingsPage, () => {
  beforeEach(() => {
    pinClock();
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("who may change what", () => {
    it("lets the owner edit everyone, starting at their own agenda", async () => {
      expect.assertions(4);

      show("owner");
      const own = await panel("Leonor Vaz");

      expect(within(own).getByLabelText(m.agenda_name_label())).toHaveProperty("value", "Leonor Vaz");
      expect(screen.queryByRole("region", { name: OTHER.email })).toBeNull();

      await choose(OTHER.userId);
      const other = await panel(OTHER.email);

      expect(within(other).getByLabelText(m.agenda_name_label())).toHaveProperty("value", "");
      expect(screen.queryByRole("region", { name: "Leonor Vaz" })).toBeNull();
    });

    it("lets an artist edit only themselves, and asks for no booking limits", async () => {
      expect.assertions(5);

      const seen = show("artist");
      const own = await panel("Leonor Vaz");

      expect(within(own).getByRole("button", { name: m.agenda_artist_save() })).toBeDefined();

      await choose(OTHER.userId);
      const other = await panel(OTHER.email);

      expect(buttonsIn(other)).toStrictEqual([m.agenda_time_off_more()]);
      expect(within(other).getByText(m.agenda_bookable_no())).toBeDefined();
      expect(within(other).getAllByText(m.agenda_closed())).toHaveLength(7);
      expect(seen.map(({ key }) => key)).not.toContain(READ_LIMITS);
    });

    it("shows an assistant the hours and time off, with nothing to change", async () => {
      expect.assertions(5);

      const seen = show("assistant", ONLY_OWN);
      const own = await panel("Leonor Vaz");

      const listed = plain(when());

      await expect(within(own).findByText(listed)).resolves.toBeDefined();
      expect(within(own).getByText("18:00 – 00:00")).toBeDefined();
      expect(screen.getByText(m.agenda_settings_read_only())).toBeDefined();
      // On the whole screen, not only in the artist's panel.
      expect(buttonsIn(document.body)).toStrictEqual([m.agenda_time_off_more()]);
      expect(seen.map(({ key }) => key)).not.toContain(READ_LIMITS);
    });

    it("tells a guest it is not theirs, and asks nothing of the API", async () => {
      expect.assertions(2);

      const seen = show("guest");

      await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
      expect(seen).toStrictEqual([]);
    });

    it("links to the services, and has no select for one artist", async () => {
      expect.assertions(2);

      show("owner", ONLY_OWN);
      await panel("Leonor Vaz");

      expect(screen.getByRole("link", { name: m.services_title() }).getAttribute("href")).toBe("/app/services");
      expect(screen.queryByLabelText(m.agenda_artist())).toBeNull();
    });
  });

  describe("booking limits", () => {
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

    it("saves both, and sends the booking switch back as it was", async () => {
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
