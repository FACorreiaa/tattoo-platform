import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { session } from "./agendaFixtures.ts";
import { bodies, errorOf, press } from "./agendaHarness.ts";
import { reading, UPDATE } from "./agendaPagesHarness.ts";
import { changing, openSession, refusal, typeField } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const FROM = { priceFrom: true, priceCents: 45_000, depositCents: 0 };

function paidBox(): HTMLElement {
  return screen.getByRole("checkbox", { name: m.session_deposit_paid() });
}

describe("a session's price, deposit and note", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("links the client, and the request that it came from", async () => {
    expect.assertions(2);

    await openSession(reading({ intakeId: "80000000-0000-4000-8000-000000000001" }));

    expect(screen.getByRole("link", { name: "Rita Visitante" }).getAttribute("href")).toBe(
      `/app/clients/${session().client?.id}`,
    );
    expect(screen.getByRole("link", { name: m.session_lead_open() }).getAttribute("href")).toBe(
      "/app/intakes/80000000-0000-4000-8000-000000000001",
    );
  });

  it("marks the deposit as paid with one press", async () => {
    expect.hasAssertions();

    const { seen } = await openSession(
      changing({}, { depositPaid: true }, { [UPDATE]: session({ depositPaid: true }) }),
    );

    expect(paidBox().getAttribute("aria-checked")).toBe("false");

    fireEvent.click(paidBox());

    await waitFor(() => {
      expect(paidBox().getAttribute("aria-checked")).toBe("true");
    });

    expect(bodies(seen, UPDATE)).toStrictEqual([{ depositPaid: true }]);
  });

  it("says that the deposit could not be marked", async () => {
    expect.assertions(2);

    await openSession({ ...reading(), [UPDATE]: refusal("x") });
    fireEvent.click(paidBox());

    await expect(screen.findByText(m.session_change_failed())).resolves.toBeDefined();
    expect(paidBox().getAttribute("aria-checked")).toBe("false");
  });

  it("sends only what was changed, so a starting price stays one", async () => {
    expect.assertions(4);

    const noted = { ...FROM, internalNote: "Traz referência" };
    const { seen } = await openSession(changing(FROM, noted, { [UPDATE]: session(noted) }));

    expect(screen.queryByRole("checkbox")).toBeNull();

    press(m.session_edit());

    expect(screen.getByLabelText(m.services_price_label())).toHaveProperty("value", "450");

    typeField(m.session_note_label(), " Traz referência ");
    press(m.agenda_artist_save());

    await expect(screen.findByText("Traz referência")).resolves.toBeDefined();
    expect(bodies(seen, UPDATE)).toStrictEqual([{ internalNote: "Traz referência" }]);
  });

  it("agrees a starting price as the form shows it with one tick, and offers that for no other price", async () => {
    expect.hasAssertions();

    const elsewhere = { ...FROM, priceCents: 50_000, depositCents: 2000, depositPaid: true };
    const before = { ...FROM, depositCents: 2000 };
    const { seen } = await openSession(changing(before, elsewhere, { [UPDATE]: session(elsewhere) }));
    press(m.session_edit());
    const agreed = { name: m.session_price_agreed() };
    typeField(m.services_price_label(), "400");

    expect(screen.queryByRole("checkbox", agreed)).toBeNull();

    typeField(m.services_price_label(), "450");
    // The service's price goes up in another tab: what is agreed is what is on the screen.
    fireEvent.click(paidBox());
    await screen.findByText(/desde 500\s€/u);
    fireEvent.click(screen.getByRole("checkbox", agreed));
    press(m.agenda_artist_save());

    await waitFor(() => {
      expect(bodies(seen, UPDATE)).toStrictEqual([{ depositPaid: true }, { priceCents: 45_000 }]);
    });

    cleanup();
    await openSession(reading());
    press(m.session_edit());

    expect(screen.queryByRole("checkbox", agreed)).toBeNull();
  });

  it("does not send back a price that changed elsewhere while the form was open", async () => {
    expect.hasAssertions();

    const elsewhere = { depositPaid: true, priceCents: 10_000 };
    const { seen } = await openSession(changing({}, elsewhere, { [UPDATE]: session(elsewhere) }));
    press(m.session_edit());
    fireEvent.click(paidBox());
    await screen.findByText(/^100\s€$/u);
    typeField(m.session_note_label(), "Alergia");
    press(m.agenda_artist_save());

    await waitFor(() => {
      expect(bodies(seen, UPDATE)).toStrictEqual([{ depositPaid: true }, { internalNote: "Alergia" }]);
    });
  });

  it("removes a note that was emptied, and sends a new price and deposit", async () => {
    expect.hasAssertions();

    const { seen } = await openSession(changing({ internalNote: "Alergia" }, {}, { [UPDATE]: session() }));
    press(m.session_edit());
    typeField(m.session_note_label(), "");
    typeField(m.services_price_label(), "100");
    typeField(m.services_deposit_label(), "");
    press(m.agenda_artist_save());

    await waitFor(() => {
      expect(bodies(seen, UPDATE)).toStrictEqual([{ priceCents: 10_000, depositCents: 0, internalNote: "" }]);
    });
  });

  it.each([
    [m.services_deposit_label, "90", m.services_error_deposit],
    [m.services_price_label, "", m.session_error_price_needed],
    [m.session_note_label, "a".repeat(501), m.agenda_error_note],
  ])(
    "refuses a deposit over the price, a price that is gone and a long note, on the field (%#)",
    async (label, value, message) => {
      expect.assertions(2);

      const { seen } = await openSession(reading());
      press(m.session_edit());
      typeField(label(), value);
      press(m.agenda_artist_save());

      const field = screen.getByLabelText(label());

      expect(errorOf(field)).toBe(message());
      expect(bodies(seen, UPDATE)).toStrictEqual([]);
    },
  );
});
