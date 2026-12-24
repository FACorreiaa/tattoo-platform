import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { typeDate } from "@/testing/dateField.ts";
import type { SeenRequest } from "@/testing/stubApi.ts";
import { json } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { bodies, errorOf, hintOf, press } from "./agendaHarness.ts";
import { answering, BOOK, openAgenda } from "./agendaPagesHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const IN_PORTUGAL = { phoneCountry: { prefix: "+351", national: "^[29][0-9]{8}$" } };
const CREATED = 201;

function field(label: string): HTMLInputElement {
  return screen.getByLabelText<HTMLInputElement>(label);
}

function phoneField(): HTMLInputElement {
  return field(m.client_phone_label());
}

function type(label: string, value: string): void {
  fireEvent.change(field(label), { target: { value } });
}

/** A new session for someone new, all but their telephone, at a studio whose country is `known`, or not (`{}`). */
async function openContact(known: Partial<typeof IN_PORTUGAL>): Promise<SeenRequest[]> {
  const { seen } = openAgenda("/app/agenda/new", {
    routes: { ...answering(known), [BOOK]: json(CREATED, { appointment: session(), warnings: [] }) },
  });
  await screen.findByRole("button", { name: m.session_book() });
  press(m.session_contact_new());
  type(m.client_name_label(), "Rui Novo");
  type(m.session_service_name_label(), "Retoque");
  typeDate(m.session_day(), "2027-01-14");
  type(m.session_time(), "11:00");
  return seen;
}

describe("the telephone of a new session's contact", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("starts blank, and needs no code for a number of the studio's country", async () => {
    expect.assertions(4);

    const seen = await openContact(IN_PORTUGAL);
    const phone = phoneField();

    expect(phone.value).toBe("");
    expect(hintOf(phone)).toBe(m.intake_phone_hint_other({ prefix: "+351" }));

    type(m.client_phone_label(), "912 345 678");
    press(m.session_book());

    await expect(screen.findByText(m.session_booked())).resolves.toBeDefined();
    expect(bodies(seen, BOOK)).toMatchObject([{ contact: { name: "Rui Novo", phone: "912 345 678" } }]);
  });

  it.each([
    ["another country's", IN_PORTUGAL, "612 345 678"],
    ["the code alone", IN_PORTUGAL, "+351"],
    ["every number, when the studio's country is not known", {}, "912 345 678"],
  ])("needs the code for %s", async (_what, known, typed) => {
    expect.assertions(2);

    const seen = await openContact(known);
    type(m.client_phone_label(), typed);
    press(m.session_book());

    expect(errorOf(phoneField())).toBe(m.intake_phone_error());
    expect(bodies(seen, BOOK)).toStrictEqual([]);
  });

  it("says how to write a number when the studio's country is not known", async () => {
    expect.assertions(1);

    await openContact({});

    expect(hintOf(phoneField())).toBe(m.intake_phone_hint());
  });
});
