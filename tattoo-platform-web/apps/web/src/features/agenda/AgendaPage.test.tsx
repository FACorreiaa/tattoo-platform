// `getAttribute` answers `null`.
/* oxlint-disable unicorn/no-null */
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { held, json, onceThen } from "@/testing/stubApi.ts";

import { agenda, FROM_CALENDAR, HOLIDAY, OTHER, session } from "./agendaFixtures.ts";
import { plain } from "./agendaHarness.ts";
import { AgendaPage } from "./AgendaPage.tsx";
import { answering, openAgenda, READ_AGENDA, SESSION_PATH, TWO_ARTISTS } from "./agendaPagesHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const THIS_WEEK = "4–10 de janeiro";
const NEXT_WEEK = "11–17 de janeiro";

async function week(name: string): Promise<HTMLElement> {
  const heading = await screen.findByRole("heading", { level: 2, name: (text) => plain(text) === name });
  return heading;
}

function rows(region: HTMLElement): string[] {
  return within(region)
    .getAllByRole("listitem")
    .map(({ textContent }) => plain(textContent));
}

function lastQuery(seen: readonly SeenRequest[]): URLSearchParams {
  return new URLSearchParams(seen.at(-1)?.query);
}

/** This week, of two artists, with a session on Monday and one to close; `next` answers what is asked after it. */
async function openBusyWeek(next: Handler): Promise<{ filter: HTMLElement }> {
  const over = session({ id: "over", startsAt: "2026-12-29T09:00:00Z", endsAt: "2026-12-29T10:00:00Z" });
  const first = json(200, agenda({ ...TWO_ARTISTS, appointments: [session()], needsOutcome: [over] }));
  openAgenda("/app/agenda", { routes: { [READ_AGENDA]: onceThen(first, next) } });
  await screen.findByRole("region", { name: /4 de janeiro/u });
  return { filter: screen.getByLabelText(m.agenda_artist()) };
}

describe(AgendaPage, () => {
  beforeEach(() => {
    pinClock();
    setHostZone("Europe/Madrid");
  });

  afterEach(() => {
    cleanup();
    restoreHostZone();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("shows this week by day, with the time in the studio, the client, the service and how it stands", async () => {
    expect.assertions(4);

    setHostZone("America/New_York");
    const missed = session({ id: "b", status: "no_show", startsAt: "2027-01-05T09:00:00Z", conflict: true });
    openAgenda("/app/agenda", { routes: answering({ appointments: [session(), missed], busy: [HOLIDAY] }) });
    await week(THIS_WEEK);
    const monday = await screen.findByRole("region", {
      name: new RegExp(`segunda-feira, 4 de janeiro.*${m.agenda_today()}`, "u"),
    });
    const tuesday = screen.getByRole("region", { name: "terça-feira, 5 de janeiro" });

    expect(rows(monday)).toStrictEqual([`11:00 – 12:00Rita VisitanteFlash pequeno${m.agenda_status_confirmed()}`]);
    expect(rows(tuesday)[0]).toContain(`${m.agenda_status_no_show()}${m.agenda_conflict()}`);
    expect(screen.queryByText(m.agenda_to_close())).toBeNull();
    expect(screen.queryByLabelText(m.agenda_artist())).toBeNull();
  });

  it("puts what waits for an outcome first, with its day, whatever the week, and only there", async () => {
    expect.assertions(3);

    const over = session({ startsAt: "2026-12-29T09:00:00Z", endsAt: "2026-12-29T10:00:00Z" });
    openAgenda("/app/agenda", { routes: answering({ appointments: [over], needsOutcome: [over] }) });
    const region = await screen.findByRole("region", { name: m.agenda_to_close() });
    const [row] = rows(region);

    expect(row).toContain("10:00 – 11:00Rita Visitante");
    expect(row).toContain("terça, 29/12/2026 · Flash pequeno");
    expect(screen.getByText(m.agenda_week_empty())).toBeDefined();
  });

  it("moves a week at a time and back to today, in the address, so back returns", async () => {
    expect.assertions(5);

    const { history, seen } = openAgenda("/app/agenda");
    await week(THIS_WEEK);
    fireEvent.click(screen.getByRole("link", { name: m.agenda_next_week() }));
    await week(NEXT_WEEK);

    expect(history.location.search).toBe("?week=2027-01-11");
    expect(lastQuery(seen).get("from")).toBe("2027-01-10T23:00:00.000Z");

    fireEvent.click(screen.getByRole("link", { name: m.agenda_next_week() }));
    await week("18–24 de janeiro");
    history.back();

    await expect(week(NEXT_WEEK)).resolves.toBeDefined();

    fireEvent.click(screen.getByRole("link", { name: m.agenda_previous_week() }));

    await expect(week(THIS_WEEK)).resolves.toBeDefined();

    fireEvent.click(screen.getByRole("link", { name: m.agenda_this_week() }));

    await waitFor(() => {
      expect(history.location.search).toBe("");
    });
  });

  it.each([
    { search: "", name: THIS_WEEK, current: "page" },
    { search: "?week=2027-01-06", name: THIS_WEEK, current: "page" },
    { search: "?week=2027-01-14", name: NEXT_WEEK, current: null },
  ])("marks Hoje as current only when this week is shown: '$search', $name", async ({ search, name, current }) => {
    expect.assertions(3);

    openAgenda(`/app/agenda${search}`, { routes: answering({ appointments: [session()] }) });
    await week(name);
    await screen.findAllByRole("listitem");

    expect(screen.getByRole("link", { name: m.agenda_this_week() }).getAttribute("aria-current")).toBe(current);
    expect(screen.getByRole("link", { name: m.agenda_previous_week() }).getAttribute("aria-current")).toBeNull();
    expect(screen.getByRole("link", { name: m.agenda_next_week() }).getAttribute("aria-current")).toBeNull();
  });

  it.each([
    ["any day of the week", "?week=2027-01-14", NEXT_WEEK],
    ["what is not a day", "?week=2027-13-45&artist=everyone", THIS_WEEK],
  ])("reads %s in the address", async (_what, search, name) => {
    expect.assertions(2);

    const { seen } = openAgenda(`/app/agenda${search}`);

    await expect(week(name)).resolves.toBeDefined();
    expect(lastQuery(seen).get("artistId")).toBeNull();
  });

  it("narrows to an artist when there are several, keeping the week, and names them on the rows for all", async () => {
    expect.hasAssertions();

    const { history, seen } = openAgenda("/app/agenda?week=2027-01-04", {
      routes: answering({ ...TWO_ARTISTS, appointments: [session()] }),
    });
    const [row] = rows(await screen.findByRole("region", { name: /4 de janeiro/u }));

    expect(row).toContain("Flash pequeno · Leonor Vaz");

    fireEvent.change(screen.getByLabelText(m.agenda_artist()), { target: { value: OTHER.userId } });

    await waitFor(() => {
      expect(lastQuery(seen).get("artistId")).toBe(OTHER.userId);
    });

    expect(history.location.search).toBe(`?week=2027-01-04&artist=${OTHER.userId}`);
    expect(screen.getByLabelText(m.agenda_artist())).toHaveProperty("value", OTHER.userId);
  });

  it("keeps the artists and what waits for an outcome while another week loads, and not the old days", async () => {
    expect.assertions(5);

    const waiting = held();
    const { filter } = await openBusyWeek(waiting.handler);
    fireEvent.click(screen.getByRole("link", { name: m.agenda_next_week() }));
    await week(NEXT_WEEK);

    expect(screen.getByText(m.common_loading())).toBeDefined();
    expect(filter.isConnected).toBe(true);
    expect(screen.getByRole("region", { name: m.agenda_to_close() })).toBeDefined();
    expect(screen.queryByRole("region", { name: /4 de janeiro/u })).toBeNull();

    waiting.release(Response.json({ code: "x", message: "x" }, { status: 422 }));
    await screen.findByRole("alert");

    // Another artist can still be chosen when a week fails.
    expect(filter.isConnected).toBe(true);
  });

  it("stays on the filter when the artist changes, without the other artist's sessions to close", async () => {
    expect.assertions(4);

    const waiting = held();
    const { filter } = await openBusyWeek(waiting.handler);
    filter.focus();
    fireEvent.change(filter, { target: { value: OTHER.userId } });
    await screen.findByText(m.common_loading());

    expect(document.activeElement).toBe(filter);
    expect(filter).toHaveProperty("value", OTHER.userId);
    expect(screen.queryByText(/Rita Visitante/u)).toBeNull();

    const needsOutcome = [session({ artistId: OTHER.userId })];
    waiting.release(Response.json(agenda({ ...TWO_ARTISTS, needsOutcome })));

    await expect(screen.findByRole("region", { name: m.agenda_to_close() })).resolves.toBeDefined();
  });

  it("says when a day off lasts all day", async () => {
    expect.assertions(1);

    const off = { ...HOLIDAY, startsAt: "2027-01-05T23:00:00Z", endsAt: "2027-01-06T23:00:00Z" };
    openAgenda("/app/agenda", { routes: answering({ busy: [off] }) });

    expect(rows(await screen.findByRole("region", { name: "quarta-feira, 6 de janeiro" }))).toStrictEqual([
      `${m.agenda_all_day()}${m.agenda_block()}Dentista`,
    ]);
  });

  it("says that a busy time comes from Google, and not that it is time off", async () => {
    expect.assertions(1);

    openAgenda("/app/agenda?week=2027-01-11", {
      routes: answering({ ...TWO_ARTISTS, busy: [{ ...FROM_CALENDAR, note: "Consulta" }] }),
    });

    expect(rows(await screen.findByRole("region", { name: "segunda-feira, 11 de janeiro" }))).toStrictEqual([
      `11:00 – 13:30${m.agenda_block_google()}Leonor Vaz`,
    ]);
  });

  it("shows rows on their way, then says it failed after its own one retry, and asks again", async () => {
    expect.assertions(4);

    const waiting = held();
    const failure = json(500, { code: "internal", message: "x" });
    const again = onceThen(failure, json(200, agenda()));
    openAgenda("/app/agenda?week=2027-01-04", {
      routes: { [READ_AGENDA]: onceThen(waiting.handler, again) },
    });
    // The week in the address is named before it is here.
    await week(THIS_WEEK);

    expect(screen.getByText(m.common_loading())).toBeDefined();

    waiting.release(Response.json({ code: "x", message: "x" }, { status: 500 }));
    const retry = await screen.findByRole("button", { name: m.common_retry() }, { timeout: 3000 });

    expect(screen.getByRole("alert").textContent).toBe(m.agenda_days_failed());

    fireEvent.click(retry);

    await expect(screen.findByText(m.agenda_week_empty())).resolves.toBeDefined();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("opens a session from its row, and a new one from the page's main action", async () => {
    expect.assertions(2);

    openAgenda("/app/agenda", { routes: answering({ appointments: [session()] }) });
    const row = await screen.findByRole("link", { name: /Rita Visitante/u });

    expect(row.getAttribute("href")).toBe(SESSION_PATH);
    expect(screen.getByRole("link", { name: m.session_new() }).getAttribute("href")).toBe("/app/agenda/new");
  });

  it("links to the services and the settings", async () => {
    expect.assertions(2);

    openAgenda("/app/agenda", { role: "assistant" });
    const services = await screen.findByRole("link", { name: m.services_title() });

    expect(services.getAttribute("href")).toBe("/app/services");
    expect(screen.getByRole("link", { name: m.agenda_settings_title() }).getAttribute("href")).toBe(
      "/app/agenda/settings",
    );
  });

  it("tells a guest it is not theirs, and asks nothing of the API", async () => {
    expect.assertions(2);

    const { seen } = openAgenda("/app/agenda", { role: "guest" });

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(seen).toStrictEqual([]);
  });
});
