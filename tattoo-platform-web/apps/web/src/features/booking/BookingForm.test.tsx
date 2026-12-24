import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, offline, onceThen } from "@/testing/stubApi.ts";

import { LEONOR, ONLINE, SLOTS, STUDIO_NAME, TOKEN, TUESDAY_ELEVEN, TUESDAY_TEN } from "./bookingFixtures.ts";
import { BookingForm } from "./BookingForm.tsx";
import {
  bodies,
  chips,
  choose,
  chooseTime,
  fill,
  KNOWN,
  openForm,
  press,
  refuse,
  REQUEST,
  saysField,
  saysGroup,
  setUp,
  SLOTS_READ,
  speak,
  spring,
  tearDown,
  title,
  turning,
  type,
  valueOf,
  VISITOR,
} from "./bookingHarness.ts";

const ASKED = {
  serviceId: ONLINE.id,
  artistId: LEONOR.id,
  startsAt: TUESDAY_TEN,
  asKnownClient: false,
  name: "Marta Sol",
  email: "marta@exemplo.test",
  note: "No pulso.",
  locale: "pt-PT",
};

describe(BookingForm, () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("sends what was chosen and typed, and shows the private link and until when the studio can answer", async () => {
    expect.assertions(5);

    const seen = await openForm();
    fill();
    await press(m.book_submit());

    // No `website`: a filled one is thrown away as a robot's.
    expect(bodies(seen)).toStrictEqual([ASKED]);
    expect(title()).toBe(m.book_sent_title());
    expect(valueOf(m.book_sent_link())).toBe(`${globalThis.location.origin}/demo/booking/${TOKEN}`);
    expect(
      screen.getByText(m.book_sent_body({ studio: STUDIO_NAME, date: "quarta-feira, 6 de janeiro, 10:00" })),
    ).toBeDefined();
    expect(screen.getByText(m.book_sent_email({ email: "marta@exemplo.test" }))).toBeDefined();
  });

  it("keeps the link's token out of the browser's storage and the title", async () => {
    expect.assertions(2);

    await openForm();
    fill();
    await press(m.book_submit());
    const kept = [Object.entries(localStorage), Object.entries(sessionStorage), document.title];

    expect(title()).toBe(m.book_sent_title());
    expect(JSON.stringify(kept)).not.toContain(TOKEN);
  });

  it("sends the field no person sees when something filled it", async () => {
    expect.assertions(3);

    const seen = await openForm();
    fill();
    const trap = spring("https://robot.example");

    expect(trap.tabIndex).toBe(-1);
    expect(trap.autocomplete).toBe("off");

    await press(m.book_submit());

    expect(bodies(seen)).toStrictEqual([{ ...ASKED, website: "https://robot.example" }]);
  });

  it("says that no email will come when none was left", async () => {
    expect.assertions(1);

    await openForm();
    fill();
    type(m.book_email_label(), "");
    type(m.intake_instagram_label(), "marta.sol");
    await press(m.book_submit());

    expect(screen.getByText(m.book_sent_no_email())).toBeDefined();
  });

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
    expect(saysGroup(m.book_time_label())).toBe(m.book_slot_taken());
    expect([valueOf(m.intake_name_label()), valueOf(m.book_email_label()), valueOf(m.book_note_label())]).toStrictEqual(
      ["Marta Sol", "marta@exemplo.test", "No pulso."],
    );
  });

  it("sends the next time chosen, and forgets the one that was taken", async () => {
    expect.assertions(2);

    const seen = await openForm({ [REQUEST]: onceThen(refuse(409, "slot_taken"), refuse(409, "booking_paused")) });
    fill();
    await press(m.book_submit());
    choose(m.book_time_label(), "11:00");

    expect(screen.queryByText(m.book_slot_taken())).toBeNull();

    await press(m.book_submit());

    expect(bodies(seen)).toStrictEqual([ASKED, { ...ASKED, startsAt: TUESDAY_ELEVEN }]);
  });

  it("says that the day's last time was taken beside the days", async () => {
    expect.assertions(2);

    const slots = turning(json(200, { slots: SLOTS }));
    await openForm({ [REQUEST]: refuse(409, "slot_taken"), [SLOTS_READ]: slots.handler });
    fill();
    slots.turn(json(200, { slots: SLOTS.slice(2) }));
    await press(m.book_submit());

    expect(saysGroup(m.book_day_label())).toBe(m.book_slot_taken());
    expect(chips(m.book_time_label())).toStrictEqual([]);
  });

  it("sends nothing while an answer is missing, and says which", async () => {
    expect.assertions(5);

    const seen = await openForm();
    await press(m.book_submit());

    expect(bodies(seen)).toStrictEqual([]);
    expect(saysGroup(m.book_day_label())).toBe(m.book_error_day());
    expect(saysField(m.intake_name_label())).toBe(m.intake_name_error());
    expect(saysField(m.intake_phone_label())).toBe(m.book_reach_error());
    expect(document.activeElement?.closest("[role=radiogroup]")?.getAttribute("aria-invalid")).toBe("true");
  });

  it("greets a client on their personal link, and sends no contact of theirs", async () => {
    expect.assertions(4);

    const seen = await openForm({ [VISITOR]: KNOWN });

    expect(screen.getByRole("heading", { name: m.intake_known_hello({ name: "Ana" }) })).toBeDefined();
    expect(screen.queryByLabelText(m.intake_name_label())).toBeNull();

    chooseTime();
    await press(m.book_submit());
    const { name: _name, email: _email, note: _note, ...rest } = ASKED;

    expect(bodies(seen)).toStrictEqual([{ ...rest, asKnownClient: true }]);
    expect(screen.getByText(m.book_sent_known())).toBeDefined();
  });

  it("asks for a contact when the visitor is not that client, or their link died meanwhile", async () => {
    expect.assertions(4);

    const seen = await openForm({ [VISITOR]: KNOWN });
    await press(m.intake_known_not_me({ name: "Ana" }));
    fill();
    await press(m.book_submit());

    expect(bodies(seen)).toStrictEqual([ASKED]);

    cleanup();
    await openForm({ [VISITOR]: KNOWN, [REQUEST]: refuse(422, "contact_required") });
    chooseTime();
    await press(m.book_submit());

    expect(screen.getByRole("alert").textContent).toBe(m.intake_known_gone());
    expect(screen.getByLabelText(m.intake_name_label())).toBeDefined();
    expect(document.activeElement).not.toBe(document.body);
  });

  it.each([
    [409, "booking_paused", () => m.book_error_paused()],
    [404, "booking_closed", () => m.book_error_closed()],
    [409, "too_many_open_requests", () => m.book_error_open()],
    [429, "too_many_bookings", () => m.book_error_too_many()],
    [400, "invalid_request", () => m.intake_error_request()],
    [500, "internal", () => m.book_error_unknown()],
  ])("answers %s %s in its own words, with every answer kept", async (status, code, text) => {
    expect.assertions(2);

    await openForm({ [REQUEST]: refuse(status, code) });
    fill();
    await press(m.book_submit());

    expect(screen.getByRole("alert").textContent).toBe(text());
    expect(valueOf(m.intake_name_label())).toBe("Marta Sol");
  });

  it.each([
    ["invalid_name", () => m.intake_name_label(), () => m.intake_name_error()],
    ["invalid_phone", () => m.intake_phone_label(), () => m.intake_phone_error()],
    ["invalid_instagram", () => m.intake_instagram_label(), () => m.intake_instagram_error()],
    ["invalid_email", () => m.book_email_label(), () => m.intake_email_error()],
    ["contact_required", () => m.intake_phone_label(), () => m.book_reach_error()],
    ["invalid_note", () => m.book_note_label(), () => m.book_note_error({ max: "500" })],
  ])("puts %s on its field", async (code, label, text) => {
    expect.assertions(2);

    await openForm({ [REQUEST]: refuse(422, code) });
    fill();
    await press(m.book_submit());

    expect(saysField(label())).toBe(text());
    expect(document.activeElement).toBe(screen.getByLabelText(label()));
  });

  it("does not say that a request without an answer failed, nor that its time was someone else's", async () => {
    expect.assertions(4);

    const seen = await openForm({ [REQUEST]: onceThen(offline, refuse(409, "slot_taken")) });
    fill();
    await press(m.book_submit());

    expect(screen.getByRole("alert").textContent).toBe(m.book_error_unknown());

    await press(m.book_submit());

    expect(bodies(seen)).toHaveLength(2);
    expect(saysGroup(m.book_time_label())).toBe(m.book_slot_maybe_yours());

    cleanup();
    await openForm({ [REQUEST]: onceThen(offline, refuse(409, "too_many_open_requests")) });
    fill();
    await press(m.book_submit());
    await press(m.book_submit());

    expect(screen.getByRole("alert").textContent).toBe(m.book_error_open_maybe_yours());
  });

  it("keeps the answers, and then the link, through a change of language", async () => {
    expect.assertions(3);

    await openForm();
    fill();
    await speak("en");

    expect(valueOf(m.intake_name_label())).toBe("Marta Sol");

    await press(m.book_submit());
    await speak("es");

    expect(title()).toBe(m.book_sent_title());
    expect(valueOf(m.book_sent_link())).toContain(TOKEN);
  });
});
