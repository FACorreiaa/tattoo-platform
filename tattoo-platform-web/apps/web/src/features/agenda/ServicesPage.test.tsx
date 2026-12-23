import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { held, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { FLASH, LONG, OLD } from "./agendaFixtures.ts";
import { bodies, errorOf, plain, press } from "./agendaHarness.ts";
import { ServicesPage } from "./ServicesPage.tsx";

const LIST = "GET /agenda/services";
const CREATE = "POST /agenda/services";
const SAVE = `PUT /agenda/services/${FLASH.id}`;
const ARCHIVE = `POST /agenda/services/${FLASH.id}/archive`;
const FLASH_INPUT = {
  name: FLASH.name,
  description: FLASH.description,
  priceCents: 8000,
  priceFrom: false,
  durationMinutes: 60,
  depositCents: 2050,
  bookableOnline: true,
};

function show(role: Parameters<typeof renderAsMember>[0], routes: Routes = {}): SeenRequest[] {
  const seen = stubApi({
    [LIST]: json(200, { items: [FLASH, LONG, OLD] }),
    "GET /me": json(500, {}),
    ...routes,
  });
  renderAsMember(role, ServicesPage, "/app/services");
  return seen;
}

function type(label: string, value: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

async function edit(): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name: m.services_edit_named({ name: FLASH.name }) }));
}

describe(ServicesPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("lists the services with their price, duration and deposit, and the archived ones apart", async () => {
    expect.assertions(4);

    show("owner");
    const list = await screen.findByRole("list", { name: m.services_title() });
    const [flash, long] = within(list).getAllByTestId("service-row");

    expect(plain(flash?.textContent)).toContain(
      `80 € · 1 h · ${m.services_deposit({ amount: "20,50 €" })}${m.services_online()}`,
    );
    expect(plain(long?.textContent)).toContain(
      `${m.services_price_from({ amount: "450 €" })} · 2 h 30 min${m.services_edit()}`,
    );
    expect(within(list).queryByText(OLD.name)).toBeNull();

    const archived = screen.getByRole("region", { name: m.services_archived_title() });

    expect(within(archived).getByText(OLD.name)).toBeDefined();
  });

  it.each(["artist", "assistant"] as const)("lets an %s read, and change nothing", async (role) => {
    expect.assertions(3);

    show(role);

    await expect(screen.findByText(FLASH.name)).resolves.toBeDefined();
    expect(screen.getByText(m.services_read_only())).toBeDefined();
    expect(screen.queryAllByRole("button")).toStrictEqual([]);
  });

  it("tells a guest it is not theirs, and asks nothing of the API", async () => {
    expect.assertions(2);

    const seen = show("guest");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(seen).toStrictEqual([]);
  });

  it("links to the agenda settings", async () => {
    expect.assertions(1);

    show("owner");
    const link = await screen.findByRole("link", { name: m.agenda_settings_title() });

    expect(link.getAttribute("href")).toBe("/app/agenda/settings");
  });

  it("adds a service, says so and gives focus back to the button", async () => {
    expect.assertions(4);

    const added = { ...LONG, id: "30000000-0000-4000-8000-000000000009", name: "Fine line" };
    const seen = show("owner", {
      [LIST]: onceThen(json(200, { items: [FLASH] }), json(200, { items: [FLASH, added] })),
      [CREATE]: json(201, added),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.services_add() }));

    expect(document.activeElement).toBe(screen.getByLabelText(m.services_name_label()));

    type(m.services_name_label(), "Fine line");
    type(m.services_price_label(), "450");
    type(m.services_duration_label(), "150");
    fireEvent.click(screen.getByRole("checkbox", { name: m.services_price_from_label() }));
    press(m.services_save());

    await expect(screen.findByText(m.services_saved({ name: "Fine line" }))).resolves.toBeDefined();
    expect(bodies(seen, CREATE)).toStrictEqual([
      {
        name: "Fine line",
        description: "",
        priceCents: 45_000,
        priceFrom: true,
        durationMinutes: 150,
        depositCents: 0,
        bookableOnline: false,
      },
    ]);
    expect(document.activeElement).toBe(screen.getByRole("button", { name: m.services_add() }));
  });

  it("asks nothing of the API for a blank form, and goes to the first field at fault", async () => {
    expect.hasAssertions();

    const seen = show("owner");
    fireEvent.click(await screen.findByRole("button", { name: m.services_add() }));
    press(m.services_save());

    const name = screen.getByLabelText(m.services_name_label());

    await waitFor(() => {
      expect(errorOf(name)).toBe(m.services_error_name());
    });

    expect(document.activeElement).toBe(name);
    expect(bodies(seen, CREATE)).toStrictEqual([]);
  });

  it("edits a service in its own place, sending every field, once when it is submitted again meanwhile", async () => {
    expect.hasAssertions();

    const waiting = held();
    const seen = show("owner", { [SAVE]: waiting.handler });
    await edit();
    type(m.services_deposit_label(), "");
    press(m.services_save());
    // As Enter in a field does, which the pending button cannot stop.
    fireEvent.submit(screen.getByRole("form"));

    await waitFor(() => {
      expect(bodies(seen, SAVE)).toStrictEqual([{ ...FLASH_INPUT, depositCents: 0 }]);
    });
    await pause(20);

    expect(bodies(seen, SAVE)).toHaveLength(1);

    waiting.release(Response.json({ ...FLASH, depositCents: 0 }));

    await expect(screen.findByText(m.services_saved({ name: FLASH.name }))).resolves.toBeDefined();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: m.services_edit_named({ name: FLASH.name }) }),
    );
  });

  it("closes the form of a service that was archived in another tab, so the others can be edited", async () => {
    expect.assertions(3);

    const archived = json(200, { items: [LONG, { ...FLASH, archived: true }] });
    show("owner", { [LIST]: onceThen(json(200, { items: [FLASH, LONG] }), archived) });
    await edit();
    // Back on this tab: the list is read again.
    globalThis.dispatchEvent(new Event("visibilitychange"));
    await screen.findByRole("region", { name: m.services_archived_title() });

    const other = screen.getByRole("button", { name: m.services_edit_named({ name: LONG.name }) });

    expect(screen.queryByRole("form")).toBeNull();
    expect(other).toHaveProperty("disabled", false);
    expect(screen.getByRole("button", { name: m.services_add() })).toBeDefined();
  });

  it("cancels without saving", async () => {
    expect.assertions(3);

    const seen = show("owner");
    await edit();
    type(m.services_name_label(), "Outro");
    press(m.common_cancel());

    expect(screen.queryByLabelText(m.services_name_label())).toBeNull();
    expect(screen.getByText(FLASH.name)).toBeDefined();
    expect(bodies(seen, SAVE)).toStrictEqual([]);
  });

  it.each([
    ["invalid_name", m.services_name_label(), m.services_error_name()],
    ["invalid_description", m.services_description_label(), m.services_error_description()],
    ["invalid_price", m.services_price_label(), m.rules_error_minimum({ max: formatCents(1_000_000) })],
    ["invalid_duration", m.services_duration_label(), m.services_error_duration()],
    ["invalid_deposit", m.services_deposit_label(), m.services_error_deposit()],
  ])("puts a refusal on its field and keeps what was typed (%s)", async (code, label, message) => {
    expect.hasAssertions();

    show("owner", { [SAVE]: json(422, { code, message: code }) });
    await edit();
    type(m.services_name_label(), "Flash grande");
    press(m.services_save());

    await waitFor(() => {
      expect(errorOf(screen.getByLabelText(label))).toBe(message);
    });

    expect(screen.getByLabelText(m.services_name_label())).toHaveProperty("value", "Flash grande");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it.each([
    [404, "service_not_found", m.services_not_found()],
    [403, "owner_only", m.owner_only()],
    [403, "forbidden_for_guest", m.forbidden_for_guest()],
    [403, "guest_spot_inactive", m.guest_spot_inactive()],
    [500, "internal", m.services_save_failed()],
  ])("says why a save was refused and keeps what was typed (%i %s)", async (status, code, message) => {
    expect.assertions(2);

    show("owner", { [SAVE]: json(status, { code, message: code }) });
    await edit();
    type(m.services_name_label(), "Flash grande");
    press(m.services_save());
    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(message);
    expect(screen.getByLabelText(m.services_name_label())).toHaveProperty("value", "Flash grande");
  });

  it("asks before archiving, then lists the service apart and gives focus to the title", async () => {
    expect.hasAssertions();

    const archived = { ...FLASH, archived: true };
    const seen = show("owner", {
      [LIST]: onceThen(json(200, { items: [FLASH, LONG] }), json(200, { items: [LONG, archived] })),
      [ARCHIVE]: json(200, archived),
    });
    await edit();
    press(m.services_archive());
    const dialog = within(await screen.findByRole("dialog"));

    expect(dialog.getByText(m.services_archive_body())).toBeDefined();
    expect(bodies(seen, ARCHIVE)).toHaveLength(0);

    fireEvent.click(dialog.getByRole("button", { name: m.services_archive() }));
    const apart = await screen.findByRole("region", { name: m.services_archived_title() });

    expect(within(apart).getByText(FLASH.name)).toBeDefined();

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
    });
  });

  it.each([
    [404, "service_not_found", m.services_not_found()],
    [500, "internal", m.services_archive_failed()],
  ])("says in the dialog why it was not archived (%i %s)", async (status, code, message) => {
    expect.assertions(1);

    show("owner", { [ARCHIVE]: json(status, { code, message: code }) });
    await edit();
    press(m.services_archive());
    const dialog = within(await screen.findByRole("dialog"));
    fireEvent.click(dialog.getByRole("button", { name: m.services_archive() }));
    const alert = await dialog.findByRole("alert");

    expect(alert.textContent).toBe(message);
  });

  it("says what an empty list is for, and that it could not be read", async () => {
    expect.assertions(2);

    show("owner", { [LIST]: json(200, { items: [] }) });

    await expect(screen.findByText(m.services_empty())).resolves.toBeDefined();

    cleanup();
    show("owner", { [LIST]: json(422, { code: "x", message: "x" }) });

    await expect(screen.findByText(m.services_failed())).resolves.toBeDefined();
  });
});
