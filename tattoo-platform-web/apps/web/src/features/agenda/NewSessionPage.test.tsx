import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { typeDate } from "@/testing/dateField.ts";
import { json, onceThen } from "@/testing/stubApi.ts";

import { FLASH, LONG, OTHER, OWN, session } from "./agendaFixtures.ts";
import { bodies, errorOf, hintOf, press } from "./agendaHarness.ts";
import { answering, BOOK, openAgenda, READ_AGENDA, READ_SERVICES, SESSION_PATH } from "./agendaPagesHarness.ts";
import { NewSessionPage } from "./NewSessionPage.tsx";
import { pinClock } from "./settingsHarness.ts";

const PATH = "/app/agenda/new";
const ANA = { id: "00000000-0000-4000-8000-000000000008", name: "Ana Sousa", email: "ana@example.test" };
const SEARCH = { "GET /clients": json(200, { items: [ANA], total: 1 }) };
const SAVED = json(201, { appointment: session(), warnings: ["outside_hours", "over_busy"] });
const START = { startsAt: "2027-01-14T10:00:00.000Z", durationMinutes: 60 };

function field(label: string): HTMLInputElement {
  return screen.getByLabelText<HTMLInputElement>(label);
}

function type(label: string, value: string): void {
  fireEvent.change(field(label), { target: { value } });
}

/** The form, once what it needs is here. */
async function form(): Promise<void> {
  await screen.findByRole("button", { name: m.session_book() });
}

/** Thursday 14 January 2027 at 11:00 in the studio. */
function typeWhen(): void {
  typeDate(m.session_day(), "2027-01-14");
  type(m.session_time(), "11:00");
}

function typeContact(): void {
  press(m.session_contact_new());
  type(m.client_name_label(), "Rui Novo");
  type(m.client_phone_label(), "+351 912 345 678");
}

async function pickAna(): Promise<void> {
  fireEvent.change(screen.getByRole("combobox", { name: m.session_client_label() }), { target: { value: "ana" } });
  fireEvent.click(await screen.findByRole("option", { name: /Ana Sousa/u }));
}

describe(NewSessionPage, () => {
  beforeEach(() => {
    pinClock();
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("books a client for a service, which fills the duration and the price, and opens the session", async () => {
    expect.assertions(4);

    const { pathname, seen } = openAgenda(PATH, { routes: { ...SEARCH, [BOOK]: SAVED } });
    await form();
    await pickAna();
    type(m.session_service_label(), LONG.id);

    const [price, duration] = [field(m.services_price_label()), field(m.services_duration_label())];

    expect([price.value, duration.value, hintOf(price)]).toStrictEqual(["450", "150", m.session_price_from_hint()]);

    typeWhen();
    press(m.session_book());

    await expect(screen.findByText(m.session_booked())).resolves.toBeDefined();
    expect(pathname()).toBe(SESSION_PATH);
    expect(bodies(seen, BOOK)).toStrictEqual([
      {
        artistId: OWN.userId,
        clientId: ANA.id,
        serviceId: LONG.id,
        ...START,
        durationMinutes: 150,
        notifyClient: true,
      },
    ]);
  });

  it("agrees a starting price as it stands with one tick, which only such a price has", async () => {
    expect.assertions(5);

    const { seen } = openAgenda(PATH, { routes: { [BOOK]: SAVED } });
    await form();
    typeContact();
    const agreed = { name: m.session_price_agreed() };

    expect(screen.queryByRole("checkbox", agreed)).toBeNull();

    type(m.session_service_label(), LONG.id);
    fireEvent.click(screen.getByRole("checkbox", agreed));
    // Another service's price is not the one that was agreed.
    type(m.session_service_label(), FLASH.id);

    expect(screen.queryByRole("checkbox", agreed)).toBeNull();

    type(m.session_service_label(), LONG.id);

    expect(screen.getByRole("checkbox", agreed).getAttribute("aria-checked")).toBe("false");

    fireEvent.click(screen.getByRole("checkbox", agreed));
    typeWhen();
    press(m.session_book());

    await expect(screen.findByText(m.session_booked())).resolves.toBeDefined();
    expect(bodies(seen, BOOK)).toMatchObject([{ serviceId: LONG.id, priceCents: 45_000 }]);
  });

  it("does not agree the price it filled in when the service's changed elsewhere meanwhile", async () => {
    expect.assertions(3);

    const dearer = { ...LONG, name: "Sessão longa e cara", priceCents: 50_000, depositCents: 46_000 };
    const services = onceThen(json(200, { items: [LONG] }), json(200, { items: [dearer] }));
    const { queryClient, seen } = openAgenda(PATH, { routes: { [READ_SERVICES]: services, [BOOK]: SAVED } });
    await form();
    typeContact();
    type(m.session_service_label(), LONG.id);
    typeWhen();
    await queryClient.refetchQueries();
    await screen.findByRole("option", { name: dearer.name });
    const price = field(m.services_price_label());

    expect([price.value, hintOf(price)]).toStrictEqual(["450", m.session_price_from_hint()]);

    press(m.session_book());

    await expect(screen.findByText(m.session_booked())).resolves.toBeDefined();
    expect(bodies(seen, BOOK)).toStrictEqual([
      expect.not.objectContaining({ priceCents: expect.anything() as unknown }),
    ]);
  });

  it("shows the warnings about its time on the session's page, once", async () => {
    expect.assertions(3);

    openAgenda(PATH, { routes: { [BOOK]: SAVED } });
    await form();
    typeContact();
    type(m.session_service_label(), FLASH.id);
    typeWhen();
    press(m.session_book());

    await expect(screen.findByText(m.session_warning_hours())).resolves.toBeDefined();
    expect(screen.getByText(m.session_warning_busy())).toBeDefined();

    cleanup();
    openAgenda(SESSION_PATH);
    await screen.findByRole("heading", { level: 1, name: "Rita Visitante" });

    expect(screen.queryByText(m.session_warning_hours())).toBeNull();
  });

  it("forgets the client picked as soon as another name is typed", async () => {
    expect.assertions(2);

    const { seen } = openAgenda(PATH, { routes: SEARCH });
    await form();
    await pickAna();
    const client = screen.getByRole("combobox", { name: m.session_client_label() });
    fireEvent.change(client, { target: { value: "Ana Sou" } });
    press(m.session_book());

    expect(errorOf(client)).toBe(m.session_client_error());
    expect(bodies(seen, BOOK)).toStrictEqual([]);
  });

  it("keeps everything typed when the hour is taken, and says so on the hour", async () => {
    expect.hasAssertions();

    const taken = json(409, { code: "slot_taken", message: "" });
    const { pathname } = openAgenda(PATH, { routes: { [BOOK]: onceThen(taken, SAVED) } });
    await form();
    typeContact();
    type(m.session_service_name_label(), "Retoque");
    typeWhen();
    press(m.session_book());

    const time = field(m.session_time());
    await waitFor(() => {
      expect(errorOf(time)).toBe(m.session_slot_taken());
    });

    expect(document.activeElement).toBe(time);
    expect([field(m.client_name_label()).value, time.value]).toStrictEqual(["Rui Novo", "11:00"]);
    expect(pathname()).toBe(PATH);

    type(m.session_time(), "12:00");
    press(m.session_book());

    await expect(screen.findByText(m.session_booked())).resolves.toBeDefined();
  });

  it.each([
    ["invalid_time", () => field(m.session_day()), m.session_error_far],
    ["invalid_phone", () => field(m.client_phone_label()), m.client_phone_invalid],
    ["invalid_email", () => field(m.client_email_label()), m.client_email_invalid],
    ["invalid_instagram", () => field(m.client_instagram_label()), m.client_instagram_invalid],
    ["invalid_contact_name", () => field(m.client_name_label()), m.services_error_name],
    ["contact_required", () => field(m.client_phone_label()), m.session_contact_required],
    ["service_not_found", () => field(m.session_service_label()), m.services_not_found],
    ["invalid_name", () => field(m.session_service_name_label()), m.services_error_name],
    ["invalid_duration", () => field(m.services_duration_label()), m.services_error_duration],
    ["invalid_deposit", () => field(m.services_price_label()), m.session_error_price_deposit],
    ["invalid_note", () => field(m.session_note_label()), m.agenda_error_note],
  ])("puts the API's %s on its field", async (code, at, message) => {
    expect.hasAssertions();

    openAgenda(PATH, { routes: { [BOOK]: json(422, { code, message: "" }) } });
    await form();
    typeContact();
    type(m.session_service_name_label(), "Retoque");
    typeWhen();
    press(m.session_book());

    await waitFor(() => {
      expect(errorOf(at())).toBe(message());
    });
  });

  it("says when the clocks skip the hour typed, and which one it becomes", async () => {
    expect.assertions(2);

    openAgenda(PATH);
    await form();
    const time = field(m.session_time());
    typeDate(m.session_day(), "2027-03-28");
    type(m.session_time(), "02:30");

    expect(hintOf(time)).toBe(m.session_time_jump({ time: "03:00" }));

    type(m.session_time(), "03:30");

    expect(hintOf(time)).toBeUndefined();
  });

  it("starts at the signed-in artist, and asks which one only when there are several", async () => {
    expect.assertions(2);

    openAgenda(PATH, { routes: answering({ artists: [OTHER, OWN] }) });
    await form();

    expect(field(m.agenda_artist()).value).toBe(OWN.userId);

    cleanup();
    openAgenda(PATH);
    await form();

    expect(screen.queryByLabelText(m.agenda_artist())).toBeNull();
  });

  it("offers the services that are not archived, and other work", async () => {
    expect.assertions(1);

    openAgenda(PATH);
    await form();
    const options = within(field(m.session_service_label())).getAllByRole("option");

    expect(options.map(({ textContent }) => textContent)).toStrictEqual([
      m.session_service_other(),
      FLASH.name,
      LONG.name,
    ]);
  });

  it("says that it could not be prepared, and asks nothing for a guest", async () => {
    expect.assertions(3);

    openAgenda(PATH, { routes: { [READ_AGENDA]: json(422, { code: "x", message: "" }) } });

    await expect(screen.findByText(m.session_prepare_failed())).resolves.toBeDefined();

    cleanup();
    const { seen } = openAgenda(PATH, { role: "guest" });

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(seen).toStrictEqual([]);
  });
});
