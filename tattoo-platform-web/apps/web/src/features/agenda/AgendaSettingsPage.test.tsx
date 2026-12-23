import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { OTHER } from "./agendaFixtures.ts";
import { bodies, plain } from "./agendaHarness.ts";
import { AgendaSettingsPage } from "./AgendaSettingsPage.tsx";
import { READ_LIMITS, READ_POLICIES, pinClock, show, panel, choose, ONLY_OWN, when } from "./settingsHarness.ts";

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
      expect([...bodies(seen, READ_LIMITS), ...bodies(seen, READ_POLICIES)]).toStrictEqual([]);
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
      expect([...bodies(seen, READ_LIMITS), ...bodies(seen, READ_POLICIES)]).toStrictEqual([]);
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
});
