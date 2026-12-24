import { parseDate } from "@internationalized/date";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { FLASH, LONG, OWN } from "./agendaFixtures.ts";
import type { BookDraft } from "./bookDraft.ts";
import { startBooking } from "./bookDraft.ts";
import { checkBooking } from "./bookSession.ts";
import { priceError } from "./serviceForm.ts";
import { pinClock } from "./settingsHarness.ts";

const ANA = { id: "00000000-0000-4000-8000-000000000009", name: "Ana Sousa", hasEmail: true };
const STUDIO = { timeZone: "Europe/Lisbon", phoneCountry: undefined, services: [FLASH, LONG] };

/** What choosing the long session leaves in the draft, besides the price that is shown. */
const LONG_CHOSEN = { service: LONG.id, servicePrice: LONG.priceCents };

/** A draft that can be sent: Ana, for a name with no price, on 14 January 2027 at 10:00. */
function draft(patch: Partial<BookDraft> = {}): BookDraft {
  const day = parseDate("2027-01-14");
  return { ...startBooking(OWN.userId), client: ANA, serviceName: " Retoque ", day, time: "10:00", ...patch };
}

describe(checkBooking, () => {
  beforeEach(pinClock);

  afterEach(() => {
    vi.useRealTimers();
  });

  it("sends who, what and when, and nothing that was not typed", () => {
    expect(checkBooking(draft(), STUDIO).input).toStrictEqual({
      artistId: OWN.userId,
      clientId: ANA.id,
      serviceName: "Retoque",
      startsAt: "2027-01-14T10:00:00.000Z",
      durationMinutes: 60,
      notifyClient: true,
    });
  });

  it.each([
    ["left as the service has it", "450", undefined],
    ["changed", "400", 40_000],
    ["agreed at nothing", "0", 0],
  ])("sends the price only when it is an agreed one: %s", (_what, price, priceCents) => {
    const { input } = checkBooking(draft({ ...LONG_CHOSEN, price }), STUDIO);

    expect([input?.serviceId, input?.serviceName, input?.priceCents]).toStrictEqual([LONG.id, undefined, priceCents]);
  });

  it.each([
    ["the one it was filled with", "450", undefined],
    ["the service's new one, typed", "500", 50_000],
  ])("compares the price with the one that was filled in, not the service's as it is now: %s", (_what, price, sent) => {
    const services = [{ ...LONG, priceCents: 50_000 }];
    const { errors, input } = checkBooking(draft({ ...LONG_CHOSEN, price }), { ...STUDIO, services });

    expect([errors, input?.serviceId, input?.priceCents]).toStrictEqual([{}, LONG.id, sent]);
  });

  it.each([
    [0, 45_000, undefined],
    [46_000, undefined, m.session_error_price_deposit()],
  ])("agrees a starting price as it stands once ticked, but not under a deposit of %d", (depositCents, sent, error) => {
    const services = [{ ...LONG, depositCents }];
    const checked = checkBooking(draft({ ...LONG_CHOSEN, price: "450", isAgreed: true }), { ...STUDIO, services });

    expect([checked.input?.priceCents, checked.errors.price]).toStrictEqual([sent, error]);
  });

  it("sends a contact with what was given, and not a blank telephone", () => {
    const contact = { isNewContact: true, name: " Rui ", phone: " ", instagram: "@rui" };

    expect(checkBooking(draft(contact), STUDIO).input).toMatchObject({ contact: { name: "Rui", instagram: "@rui" } });
    expect(checkBooking(draft(contact), STUDIO).input).not.toHaveProperty("clientId");
  });

  it("books a lead instead of whoever is typed", () => {
    const { input } = checkBooking(draft({ client: undefined }), { ...STUDIO, lead: { id: "lead" } });

    expect(input).toMatchObject({ intakeId: "lead" });
    expect(input).not.toHaveProperty("clientId");
  });

  it.each([
    ["nobody", { client: undefined }, { client: m.session_client_error() }],
    [
      "a contact with nothing",
      { isNewContact: true, name: "", phone: " " },
      { name: m.services_error_name(), phone: m.session_contact_required() },
    ],
    ["no service and no name", { serviceName: " " }, { serviceName: m.services_error_name() }],
    // oxlint-disable-next-line unicorn/no-null -- DateField's "no day"
    ["no day and no time", { day: null, time: "" }, { day: m.agenda_error_day(), time: m.agenda_error_time() }],
    ["a service without a price", { service: FLASH.id, price: "" }, { price: priceError() }],
    [
      "a price under the service's deposit",
      { service: FLASH.id, price: "20" },
      { price: m.session_error_price_deposit() },
    ],
    ["a service that is gone", { service: "gone" }, { service: m.services_not_found() }],
    ["a long note", { note: "a".repeat(501) }, { note: m.agenda_error_note() }],
  ])("refuses %s, on its field", (_what, patch, errors) => {
    const checked = checkBooking(draft(patch), STUDIO);

    expect(checked).toStrictEqual({ errors });
  });
});
