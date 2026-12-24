import { fireEvent, screen, within } from "@testing-library/react";

import { OWN, READ_CALENDAR } from "@/features/agenda/agendaFixtures.ts";
import { press } from "@/features/agenda/agendaHarness.ts";
import { openSettings } from "@/features/agenda/settingsHarness.ts";
import { setLocale } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { json, onceThen } from "@/testing/stubApi.ts";

import type { CalendarConnection, CalendarInfo } from "./calendarQueries.ts";

// The tests read words, dates and hours as pt-PT writes them, those in a table of cases too: before any test runs.
setLocale("pt-PT");

const OK = 200;
const CONFLICT = 409;
const READ_LIST = "GET /agenda/calendar/calendars";
const START = "POST /agenda/calendar/connect";
const SAVE_CHOICE = "PATCH /agenda/calendar";
const DISCONNECT = "DELETE /agenda/calendar";

const MAIN: CalendarInfo = { id: "ana@example.test", name: "Principal", selected: true };
const PRIVATE: CalendarInfo = { id: "pessoal@example.test", name: "Pessoal", selected: false };
const FAMILY: CalendarInfo = { id: "familia@example.test", name: "Família", selected: false };

/** Connected, with everything allowed and done. Read at 11:05 in the studio, which is an hour ahead of UTC. */
const CONNECTED: CalendarConnection = {
  status: "active",
  canWrite: true,
  canReadBusy: true,
  calendarReady: true,
  accountLabel: MAIN.id,
  lastReadAt: "2027-01-04T10:05:00Z",
  unreadable: [],
};

/** Google ended the access. */
const BROKEN: CalendarConnection = { ...CONNECTED, status: "needs_reauth" };

/** What the API refuses with `code`. */
function refusal(code: string, status = CONFLICT): Handler {
  return json(status, { code, message: "" });
}

/** A read that fails is asked for once more, a second later, before the page says so. */
const AFTER_RETRY = { timeout: 3000 };

/** Fails, its one retry too, and answers when it is asked for again. */
function failingFirst(failure: Handler, after: Handler): Handler {
  return onceThen(failure, onceThen(failure, after));
}

interface OpenCardOptions {
  role?: Parameters<typeof openSettings>[0];
  routes?: Routes;
  search?: string;
}

/** The settings of a studio with one artist, the signed-in user, whose connection is `connection`. */
function openCard(
  connection: CalendarConnection,
  { role = "artist", routes = {}, search = "" }: OpenCardOptions = {},
): ReturnType<typeof openSettings> {
  const answers: Routes = {
    "GET /agenda/artists": json(OK, { items: [OWN] }),
    [READ_CALENDAR]: json(OK, connection),
    [READ_LIST]: json(OK, { items: [MAIN, PRIVATE, FAMILY] }),
  };
  return openSettings(role, { ...answers, ...routes }, search);
}

/** The card, once it is there. */
async function card(): Promise<HTMLElement> {
  const region = await screen.findByRole("region", { name: m.calendar_title() });
  return region;
}

function heading(): HTMLElement {
  return screen.getByRole("heading", { name: m.calendar_title() });
}

/** The box of a calendar, once the list is there. */
async function box(name: string): Promise<HTMLElement> {
  const found = await within(await card()).findByRole("checkbox", { name });
  return found;
}

/** Sends the card's own form: the artist's hours have a "Guardar" too. */
async function save(): Promise<void> {
  const principal = await box("Principal");
  const form = principal.closest("form");
  if (form !== null) {
    fireEvent.submit(form);
  }
}

async function toggle(name: string): Promise<void> {
  fireEvent.click(await box(name));
}

/** "Desligar", and yes. */
async function disconnect(): Promise<void> {
  await card();
  press(m.calendar_disconnect());
  await screen.findByRole("dialog", { name: m.calendar_disconnect_title() });
  press(m.calendar_disconnect());
}

export { NOT_CONNECTED } from "./calendarQueries.ts";
export {
  AFTER_RETRY,
  box,
  BROKEN,
  card,
  CONNECTED,
  disconnect,
  DISCONNECT,
  failingFirst,
  FAMILY,
  heading,
  MAIN,
  openCard,
  PRIVATE,
  READ_CALENDAR,
  READ_LIST,
  refusal,
  save,
  SAVE_CHOICE,
  START,
  toggle,
};
