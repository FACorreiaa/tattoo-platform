import { fireEvent, screen, within } from "@testing-library/react";

import { m } from "@/paraglide/messages.js";
import { typeDate } from "@/testing/dateField.ts";
import { renderAsMember } from "@/testing/session.tsx";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { AGENDA, HOLIDAY, OTHER, OWN, SETTINGS } from "./agendaFixtures.ts";
import { AgendaSettingsPage } from "./AgendaSettingsPage.tsx";
import { formatBlock } from "./timeOffForm.ts";

const OK = 200;
const SERVER_ERROR = 500;
const ARTISTS = "GET /agenda/artists";
const READ_AGENDA = "GET /agenda";
const READ_LIMITS = "GET /agenda/settings";
const SAVE_LIMITS = "PUT /agenda/settings";
const SAVE_OWN = `PUT /agenda/artists/${OWN.userId}`;
const SAVE_OTHER = `PUT /agenda/artists/${OTHER.userId}`;
const ADD_BLOCK = "POST /agenda/busy-blocks";
const REMOVE_BLOCK = `DELETE /agenda/busy-blocks/${HOLIDAY.id}`;
const TUESDAY = "Terça-feira";
const MONDAY = "Segunda-feira";
const WHEN = formatBlock(HOLIDAY, AGENDA.timeZone);
const DAY_MS = 86_400_000;

function show(role: Parameters<typeof renderAsMember>[0], routes: Routes = {}): SeenRequest[] {
  const seen = stubApi({
    [ARTISTS]: json(OK, { items: [OTHER, OWN] }),
    [READ_AGENDA]: json(OK, AGENDA),
    [READ_LIMITS]: json(OK, SETTINGS),
    "GET /me": json(SERVER_ERROR, {}),
    ...routes,
  });
  renderAsMember(role, AgendaSettingsPage, "/app/agenda/settings");
  return seen;
}

/** The shown artist's fields; the other artists' are hidden, which only roles see. */
async function panel(name: string): Promise<HTMLElement> {
  const region = await screen.findByRole("region", { name });
  return region;
}

async function choose(userId: string): Promise<void> {
  fireEvent.change(await screen.findByLabelText(m.agenda_artist()), { target: { value: userId } });
}

function setTime(field: HTMLElement | undefined, value: string): void {
  if (field !== undefined) {
    fireEvent.change(field, { target: { value } });
  }
}

function typeIn(region: HTMLElement, label: string, value: string): void {
  fireEvent.change(within(region).getByLabelText(label), { target: { value } });
}

/** The starts and ends typed on `day`, in order. */
function times(region: HTMLElement, day: string): HTMLInputElement[] {
  return [...within(region).getByRole("group", { name: day }).querySelectorAll<HTMLInputElement>("input")];
}

/** Types time off in the shown artist's form: 11 January from 09:00 to 10:00. */
function typeTimeOff(): void {
  typeDate(m.agenda_time_off_start_day(), "2027-01-11");
  typeDate(m.agenda_time_off_end_day(), "2027-01-11");
  fireEvent.change(screen.getByLabelText(m.agenda_time_off_start_time()), { target: { value: "09:00" } });
  fireEvent.change(screen.getByLabelText(m.agenda_time_off_end_time()), { target: { value: "10:00" } });
}

const ONLY_OWN = { [ARTISTS]: json(OK, { items: [OWN] }) };

export {
  ARTISTS,
  READ_AGENDA,
  READ_LIMITS,
  SAVE_LIMITS,
  SAVE_OWN,
  SAVE_OTHER,
  ADD_BLOCK,
  REMOVE_BLOCK,
  TUESDAY,
  MONDAY,
  WHEN,
  DAY_MS,
  show,
  panel,
  choose,
  setTime,
  typeIn,
  times,
  typeTimeOff,
  ONLY_OWN,
};
