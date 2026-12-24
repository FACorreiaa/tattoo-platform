import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, offline, onceThen } from "@/testing/stubApi.ts";

import { SLOTS, TUESDAY_ELEVEN, TUESDAY_TEN } from "./bookingFixtures.ts";
import {
  bodies,
  chips,
  choose,
  fill,
  focused,
  openForm,
  press,
  refuse,
  REQUEST,
  setUp,
  SLOTS_READ,
  tearDown,
  turning,
  valueOf,
} from "./bookingHarness.ts";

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
