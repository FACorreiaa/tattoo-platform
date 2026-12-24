import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { gated, json, offline, onceThen } from "@/testing/stubApi.ts";

import { LEONOR, RUI, SLOTS, TUESDAY_ELEVEN, TUESDAY_TEN } from "./bookingFixtures.ts";
import {
  bodies,
  BOOKING,
  chips,
  choose,
  fill,
  focused,
  offer,
  openForm,
  press,
  refuse,
  REQUEST,
  settle,
  setUp,
  SLOTS_READ,
  tearDown,
  turning,
  valueOf,
} from "./bookingHarness.ts";

const DAY_MS = 86_400_000;

/** Ten in the morning, in Lisbon, on each of the `count` days from `first` on. */
function mornings(first: string, count: number): string[] {
  const start = Date.parse(`${first}T10:00:00Z`);
  return Array.from({ length: count }, (_unused, index) => new Date(start + index * DAY_MS).toISOString());
}

/** Answers the first period's free times, the second's, and none after that. */
function periods(first: string[], second: string[]): Handler {
  const byFrom: Readonly<Record<string, string[]>> = { "2027-01-04": first, "2027-02-04": second };
  return (request) => Response.json({ slots: byFrom[new URL(request.url).searchParams.get("from") ?? ""] ?? [] });
}

describe("a time that was taken before the request came", () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("keeps every answer when the time was taken, loads the times again and says so beside them", async () => {
    expect.assertions(4);

    const slots = turning(json(200, { slots: SLOTS }));
    await openForm({ [REQUEST]: refuse(409, "slot_taken"), [SLOTS_READ]: slots.handler });
    fill();
    // Wednesday's went too, which only a new read of the times can tell.
    slots.turn(json(200, { slots: SLOTS.slice(1, 2) }));
    await press(m.book_submit());

    expect(chips(m.book_day_label())).toHaveLength(1);
    expect(chips(m.book_time_label())).toStrictEqual(["11:00"]);
    expect(focused()).toBe(m.book_slot_taken());
    expect([valueOf(m.intake_name_label()), valueOf(m.book_email_label()), valueOf(m.book_note_label())]).toStrictEqual(
      ["Marta Sol", "marta@exemplo.test", "No pulso."],
    );
  });

  it("sends the next time chosen, and forgets the one that was taken", async () => {
    expect.assertions(3);

    const seen = await openForm({ [REQUEST]: onceThen(refuse(409, "slot_taken"), refuse(409, "booking_paused")) });
    fill();
    await press(m.book_submit());

    expect(focused()).toBe(m.book_slot_taken());

    choose(m.book_time_label(), "11:00");

    expect(screen.queryByText(m.book_slot_taken())).toBeNull();

    await press(m.book_submit());

    expect(bodies(seen)).toMatchObject([{ startsAt: TUESDAY_TEN }, { startsAt: TUESDAY_ELEVEN }]);
  });

  it("keeps the focus on why nothing was sent when the hour beside the taken one goes too", async () => {
    expect.assertions(4);

    const slots = turning(json(200, { slots: SLOTS }));
    await openForm({ [REQUEST]: refuse(409, "slot_taken"), [SLOTS_READ]: slots.handler });
    fill();
    // The session lasts two hours, so the one at eleven overlaps the taken one; noon does not.
    slots.turn(json(200, { slots: ["2027-01-05T12:00:00Z"] }));
    await press(m.book_submit());

    expect(chips(m.book_time_label())).toStrictEqual(["12:00"]);
    expect(focused()).toBe(m.book_slot_taken());

    cleanup();
    slots.turn(json(200, { slots: SLOTS }));
    await openForm({ [REQUEST]: refuse(409, "slot_taken"), [SLOTS_READ]: slots.handler });
    fill();
    slots.turn(refuse(429, "too_many_requests"));
    await press(m.book_submit());

    expect(focused()).toBe(m.book_slot_taken());
    expect(screen.queryByText(m.book_slots_too_many())).not.toBeNull();
  });

  it("says that the day's last time was taken over the days", async () => {
    expect.assertions(2);

    const slots = turning(json(200, { slots: SLOTS }));
    await openForm({ [REQUEST]: refuse(409, "slot_taken"), [SLOTS_READ]: slots.handler });
    fill();
    slots.turn(json(200, { slots: SLOTS.slice(2) }));
    await press(m.book_submit());

    expect(focused()).toBe(m.book_slot_taken());
    expect(chips(m.book_time_label())).toStrictEqual([]);
  });

  it.each([
    ["found nothing", { first: mornings("2027-01-05", 2), second: [], shown: 2, isEnd: true }],
    [
      "found a new day, the last one",
      { first: mornings("2027-01-05", 2), second: mornings("2027-02-05", 1), shown: 3, isEnd: true },
    ],
    [
      "found new days, with more to come",
      { first: mornings("2027-01-05", 15), second: mornings("2027-02-05", 15), shown: 24, isEnd: false },
    ],
  ])(
    "keeps the focus on it when more days were asked for before, and that %s",
    async (_what, { first, second, shown, isEnd }) => {
      expect.assertions(5);

      const slots = turning(periods(first, second));
      await openForm({ [REQUEST]: refuse(409, "slot_taken"), [SLOTS_READ]: slots.handler });
      await press(m.book_more_days());

      expect(chips(m.book_day_label())).toHaveLength(shown);
      // With no more days the button is gone, and what took its place has the focus.
      expect(focused() === m.book_slots_no_more()).toBe(isEnd);

      fill();
      // Read again, there are fewer: that there are no more is news, but not what the visitor waits for.
      slots.turn(periods(first.slice(1, 2), []));
      await press(m.book_submit());

      expect(chips(m.book_day_label())).toHaveLength(1);
      expect(screen.queryByText(m.book_slots_no_more())).not.toBeNull();
      expect(focused()).toBe(m.book_slot_taken());
    },
  );

  it("does not move the focus to another artist's having no more days, as nobody asked for theirs", async () => {
    expect.assertions(4);

    await openForm({ [BOOKING]: offer({ artists: [LEONOR, RUI] }) });
    choose(m.book_artist_label(), LEONOR.displayName);
    await settle();
    await press(m.book_more_days());

    expect(focused()).toBe(m.book_slots_no_more());

    choose(m.book_artist_label(), RUI.displayName);
    await settle();

    expect(chips(m.book_day_label())).toHaveLength(2);
    expect(screen.queryByText(m.book_slots_no_more())).not.toBeNull();
    expect(focused()).not.toBe(m.book_slots_no_more());
  });

  it("leaves the focus in a field that was gone to while more days were read", async () => {
    expect.assertions(2);

    const slots = turning(json(200, { slots: SLOTS }));
    await openForm({ [SLOTS_READ]: slots.handler });
    const more = gated(json(200, { slots: [] }));
    slots.turn(more.handler);
    await press(m.book_more_days());
    const name = screen.getByLabelText(m.intake_name_label());
    name.focus();
    more.open();
    await settle();

    expect(screen.queryByText(m.book_slots_no_more())).not.toBeNull();
    expect(document.activeElement).toBe(name);
  });

  it("does not say that a request without an answer failed, nor that its time was someone else's", async () => {
    expect.assertions(4);

    const seen = await openForm({ [REQUEST]: onceThen(offline, refuse(409, "slot_taken")) });
    fill();
    await press(m.book_submit());

    expect(screen.getByRole("alert").textContent).toBe(m.book_error_unknown());

    await press(m.book_submit());

    expect(bodies(seen)).toHaveLength(2);
    expect(focused()).toMatch(
      /Se deixaste um email, vê se recebeste lá o link antes de pedires outra\. Se não, fala com o estúdio\.$/u,
    );

    cleanup();
    await openForm({ [REQUEST]: onceThen(offline, refuse(409, "too_many_open_requests")) });
    fill();
    await press(m.book_submit());
    await press(m.book_submit());

    expect(focused()).toMatch(/Se deixaste um email, vê se recebeste lá o link\. Se não, fala com o estúdio\.$/u);
  });
});
