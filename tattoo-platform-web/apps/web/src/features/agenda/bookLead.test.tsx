import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { lead, LEAD_ID } from "@/features/intakes/intakesFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { typeDate } from "@/testing/dateField.ts";
import type { Handler } from "@/testing/stubApi.ts";
import { json } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { bodies, press } from "./agendaHarness.ts";
import { BOOK, openAgenda, SESSION_PATH } from "./agendaPagesHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const PATH = `/app/agenda/new?lead=${LEAD_ID}`;
const READ_LEAD = `GET /intakes/${LEAD_ID}`;
const SAVED = json(201, { appointment: session(), warnings: [] });

function openWith(patch: Parameters<typeof lead>[0], book: Handler = SAVED): ReturnType<typeof openAgenda> {
  return openAgenda(PATH, { routes: { [READ_LEAD]: json(200, lead(patch)), [BOOK]: book } });
}

async function bookIt(): Promise<void> {
  fireEvent.change(await screen.findByLabelText(m.session_service_name_label()), { target: { value: "Andorinha" } });
  typeDate(m.session_day(), "2027-01-14");
  fireEvent.change(screen.getByLabelText(m.session_time()), { target: { value: "11:00" } });
  press(m.session_book());
}

describe("a session for a lead", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("shows the lead instead of asking who it is for, and books it", async () => {
    expect.assertions(4);

    const { pathname, seen } = openWith({ status: "replied" });
    const summary = await screen.findByRole("region", { name: m.session_lead_title() });

    expect(summary.textContent).toContain("Rita Visitante");
    expect(screen.queryByRole("combobox", { name: m.session_client_label() })).toBeNull();

    await bookIt();
    await screen.findByText(m.session_booked());

    expect(pathname()).toBe(SESSION_PATH);
    expect(bodies(seen, BOOK)).toMatchObject([{ intakeId: LEAD_ID, serviceName: "Andorinha" }]);
  });

  it("sends an archived lead back to be restored first", async () => {
    expect.assertions(3);

    openWith({ status: "archived" });

    await expect(screen.findByText(m.session_lead_archived())).resolves.toBeDefined();
    expect(screen.getByRole("link", { name: m.session_lead_open() }).getAttribute("href")).toBe(
      `/app/intakes/${LEAD_ID}?status=archived`,
    );
    expect(screen.queryByRole("button", { name: m.session_book() })).toBeNull();
  });

  it("says that a lead has a session already, with the way to it, and can book another", async () => {
    expect.assertions(3);

    const { id, startsAt, status } = session();
    openWith({ status: "booked", appointment: { id, startsAt, status } });

    await expect(screen.findByText(m.session_lead_booked())).resolves.toBeDefined();
    expect(screen.getByRole("link", { name: m.session_open() }).getAttribute("href")).toBe(SESSION_PATH);
    expect(screen.getByRole("button", { name: m.session_book() })).toBeDefined();
  });

  it.each(["cancelled", "declined", "expired"] as const)(
    "says nothing of a session that was %s, as the lead has none any more",
    async (status) => {
      expect.assertions(2);

      const { id, startsAt } = session();
      openWith({ status: "booked", appointment: { id, startsAt, status } });

      await expect(screen.findByRole("button", { name: m.session_book() })).resolves.toBeDefined();
      expect(screen.queryByText(m.session_lead_booked())).toBeNull();
    },
  );

  it("says that a lead was archived meanwhile, by the button", async () => {
    expect.assertions(1);

    openWith({}, json(409, { code: "invalid_transition", message: "" }));
    await bookIt();

    await expect(screen.findByText(m.session_lead_archived())).resolves.toBeDefined();
  });

  it("says that a lead is not there", async () => {
    expect.assertions(2);

    openAgenda(PATH, { routes: { [READ_LEAD]: json(404, { code: "intake_not_found", message: "" }) } });

    await expect(screen.findByText(m.inbox_not_found())).resolves.toBeDefined();
    expect(screen.queryByRole("button", { name: m.session_book() })).toBeNull();
  });
});
