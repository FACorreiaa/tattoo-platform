import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { press } from "@/features/agenda/agendaHarness.ts";
import { pinClock } from "@/features/agenda/settingsHarness.ts";
import { m } from "@/paraglide/messages.js";
import { gated, json, onceThen } from "@/testing/stubApi.ts";

import {
  AFTER_RETRY,
  box,
  card,
  CONNECTED,
  failingFirst,
  FAMILY,
  MAIN,
  NOT_CONNECTED,
  openCard,
  PRIVATE,
  READ_CALENDAR,
  READ_LIST,
  refusal,
} from "./calendarHarness.ts";
import { CalendarList } from "./CalendarList.tsx";

describe(CalendarList, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("the calendars", () => {
    it("ticks the ones that count, under a name of their own", async () => {
      expect.assertions(2);

      openCard(CONNECTED);
      await box("Principal");
      const group = screen.getByRole("group", { name: m.calendar_choice() });
      const boxes = within(group).getAllByRole("checkbox");

      expect(boxes).toHaveLength(3);
      expect(boxes.map((each) => each.getAttribute("aria-checked"))).toStrictEqual(["true", "false", "false"]);
    });

    it("load by themselves: the rest of the card stands meanwhile", async () => {
      expect.assertions(4);

      const waiting = gated(json(200, { items: [MAIN] }));
      openCard(CONNECTED, { routes: { [READ_LIST]: waiting.handler } });

      await expect(screen.findByText(m.calendar_list_loading())).resolves.toBeDefined();
      expect(screen.getByText(m.calendar_account({ account: MAIN.id }))).toBeDefined();
      expect(screen.getByRole("button", { name: m.calendar_disconnect() })).toBeDefined();

      waiting.open();

      await expect(box("Principal")).resolves.toBeDefined();
    });

    it.each([
      [json(500, {}), m.calendar_list_failed()],
      [refusal("calendar_unavailable", 503), m.calendar_unavailable()],
    ])("say why they are not there, with the rest of the card, and are asked for again", async (failure, message) => {
      expect.assertions(4);

      openCard(CONNECTED, { routes: { [READ_LIST]: failingFirst(failure, json(200, { items: [MAIN, FAMILY] })) } });

      await expect(screen.findByText(message, {}, AFTER_RETRY)).resolves.toBeDefined();
      expect(screen.getByText(m.calendar_account({ account: MAIN.id }))).toBeDefined();
      expect(screen.getByRole("button", { name: m.calendar_disconnect() })).toBeDefined();

      press(m.common_retry());

      await expect(box("Família")).resolves.toBeDefined();
    });

    it("say so when the account has none", async () => {
      expect.assertions(2);

      openCard(CONNECTED, { routes: { [READ_LIST]: json(200, { items: [] }) } });

      await expect(screen.findByText(m.calendar_list_empty())).resolves.toBeDefined();
      expect(screen.queryByRole("group", { name: m.calendar_choice() })).toBeNull();
    });

    it("become the reconnect state when Google ended the access meanwhile", async () => {
      expect.assertions(2);

      openCard(CONNECTED, { routes: { [READ_LIST]: refusal("calendar_needs_reauth") } });

      await expect(screen.findByText(m.calendar_broken())).resolves.toBeDefined();
      expect(within(await card()).queryByRole("alert")).toBeNull();
    });

    it("go when the calendar was disconnected in another tab", async () => {
      expect.assertions(1);

      openCard(CONNECTED, {
        routes: {
          [READ_CALENDAR]: onceThen(json(200, CONNECTED), json(200, NOT_CONNECTED)),
          [READ_LIST]: refusal("calendar_not_connected"),
        },
      });

      await expect(screen.findByRole("button", { name: m.calendar_connect() })).resolves.toBeDefined();
    });
  });

  describe("a chosen calendar that cannot be read", () => {
    const UNNAMED = m.calendar_unreadable({ calendar: m.calendar_unreadable_one() });
    const TWO = { ...CONNECTED, unreadable: [PRIVATE.id, "gone@example.test"] };

    it("is named, with what it means online; one the list does not have is just a calendar", async () => {
      expect.assertions(4);

      openCard(TWO);
      const named = m.calendar_unreadable({ calendar: "“Pessoal”" });

      await expect(screen.findByText(named)).resolves.toBeDefined();
      expect(screen.getByText(UNNAMED)).toBeDefined();
      expect(screen.getByText(m.calendar_unreadable_hint())).toBeDefined();
      expect(screen.getByText(m.calendar_unreadable_gone())).toBeDefined();
    });

    it("is let go of by connecting again when the account has no calendar left to save", async () => {
      expect.assertions(2);

      openCard(
        { ...CONNECTED, unreadable: ["gone@example.test"] },
        { routes: { [READ_LIST]: json(200, { items: [] }) } },
      );

      await expect(screen.findByText(m.calendar_unreadable_gone_all())).resolves.toBeDefined();
      expect(screen.queryByText(m.calendar_unreadable_gone())).toBeNull();
    });

    it("is said without the list too, and not that it is gone from the account", async () => {
      expect.assertions(2);

      openCard(TWO, { routes: { [READ_LIST]: json(500, {}) } });
      await screen.findByText(m.calendar_list_failed(), {}, AFTER_RETRY);

      // Once, for the two: without a name they would be the same words.
      expect(screen.getAllByText(UNNAMED)).toHaveLength(1);
      expect(screen.queryByText(m.calendar_unreadable_gone())).toBeNull();
    });
  });
});
