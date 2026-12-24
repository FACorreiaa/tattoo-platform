import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { agenda } from "@/features/agenda/agendaFixtures.ts";
import { setLocale } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { json, stubApi } from "@/testing/stubApi.ts";

import type { Intake } from "./intakeQueries.ts";
import { lead, LEAD_ID } from "./intakesFixtures.ts";
import { openIntakes } from "./intakesHarness.ts";

const SESSION = "60000000-0000-4000-8000-000000000001";

async function openCard(patch: Partial<Intake>): Promise<void> {
  setLocale("pt-PT");
  stubApi({ [`GET /intakes/${LEAD_ID}`]: json(200, lead(patch)), "GET /agenda": json(200, agenda()) });
  openIntakes(`/app/intakes/${LEAD_ID}`);
  await screen.findByRole("heading", { level: 1, name: "Rita Visitante" });
}

describe("a lead's session on its card", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it.each(["new", "replied"] as const)("can be booked while the lead is %s", async (status) => {
    expect.assertions(1);

    await openCard({ status });

    expect(screen.getByRole("link", { name: m.session_book() }).getAttribute("href")).toBe(
      `/app/agenda/new?lead=${LEAD_ID}`,
    );
  });

  it.each([
    ["confirmed", m.agenda_status_confirmed, []],
    ["requested", m.agenda_status_requested, []],
    ["cancelled", m.agenda_status_cancelled, [`/app/agenda/new?lead=${LEAD_ID}`]],
    ["declined", m.agenda_status_declined, [`/app/agenda/new?lead=${LEAD_ID}`]],
    ["expired", m.agenda_status_expired, [`/app/agenda/new?lead=${LEAD_ID}`]],
  ] as const)(
    "is linked from the card, in the studio's time, when it is %s, and another is booked only once it is called off",
    async (status, label, booking) => {
      expect.assertions(3);

      const appointment = { id: SESSION, startsAt: "2027-01-14T23:30:00Z", status };
      await openCard({ status: "booked", appointment });
      const link = await screen.findByRole("link", { name: /15 de janeiro/u });
      const book = screen.queryAllByRole("link", { name: m.session_book() });

      expect(link.getAttribute("href")).toBe(`/app/agenda/${SESSION}`);
      expect(screen.getByText(label())).toBeDefined();
      expect(book.map((each) => each.getAttribute("href"))).toStrictEqual(booking);
    },
  );

  it("cannot be booked for an archived lead, even when its session is cancelled", async () => {
    expect.assertions(1);

    await openCard({
      status: "archived",
      appointment: { id: SESSION, startsAt: "2027-01-14T23:30:00Z", status: "cancelled" },
    });

    expect(screen.queryByRole("link", { name: m.session_book() })).toBeNull();
  });

  it("is not there for an archived lead without one", async () => {
    expect.assertions(2);

    await openCard({ status: "archived" });

    expect(screen.queryByRole("link", { name: m.session_book() })).toBeNull();
    expect(screen.queryByText(m.agenda_status_confirmed())).toBeNull();
  });
});
