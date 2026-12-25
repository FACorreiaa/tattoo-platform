import { fireEvent, screen, within } from "@testing-library/react";
import { vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { typeDate } from "@/testing/dateField.ts";
import { renderAsMember } from "@/testing/session.tsx";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import {
  AGENDA,
  CALENDAR_OFF,
  FLASH,
  HOLIDAY,
  LONG,
  OLD,
  OTHER,
  OWN,
  POLICIES,
  READ_CALENDAR,
  SETTINGS,
} from "./agendaFixtures.ts";
import type { BusyBlock } from "./agendaQueries.ts";
import { AgendaSettingsPage } from "./AgendaSettingsPage.tsx";
import { formatBlock } from "./timeOffForm.ts";

const OK = 200;
const SERVER_ERROR = 500;
const ARTISTS = "GET /agenda/artists";
const READ_AGENDA = "GET /agenda";
const READ_LIMITS = "GET /agenda/settings";
const SAVE_LIMITS = "PUT /agenda/settings";
const READ_POLICIES = "GET /agenda/policies";
const SAVE_POLICIES = "PUT /agenda/policies";
const READ_SERVICES = "GET /agenda/services";
const SAVE_OWN = `PUT /agenda/artists/${OWN.userId}`;
const SAVE_OTHER = `PUT /agenda/artists/${OTHER.userId}`;
const ADD_BLOCK = "POST /agenda/busy-blocks";
const REMOVE_BLOCK = `DELETE /agenda/busy-blocks/${HOLIDAY.id}`;
const TUESDAY = "Terça-feira";
const MONDAY = "Segunda-feira";
/** Ten in the morning in the studio, in the year of the fixtures: a week before `HOLIDAY`. */
const NOW = new Date("2027-01-04T09:00:00Z");
const DAY_MS = 86_400_000;

/** Pins the clock to `NOW`, and only the clock. Undo with `vi.useRealTimers()`. */
function pinClock(): void {
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
}

/** When `HOLIDAY` is, as the page says it. */
function when(): string {
  return formatBlock(HOLIDAY, AGENDA.timeZone);
}

/** `GET /agenda` as the API answers it: the time off that overlaps the range asked for. */
function agendaWith(blocks: readonly BusyBlock[]): Handler {
  return ({ url }) => {
    const { searchParams } = new URL(url);
    const [from, to] = [Date.parse(searchParams.get("from") ?? ""), Date.parse(searchParams.get("to") ?? "")];
    const busy = blocks.filter(({ startsAt, endsAt }) => Date.parse(startsAt) < to && Date.parse(endsAt) > from);
    return Response.json({ ...AGENDA, busy });
  };
}

/** The settings as `role`, opened with `search`, with what was asked of the API and the page's own cache. */
function openSettings(
  role: Parameters<typeof renderAsMember>[0],
  routes: Routes = {},
  search = "",
): ReturnType<typeof renderAsMember> & { seen: SeenRequest[] } {
  const seen = stubApi({
    [ARTISTS]: json(OK, { items: [OTHER, OWN] }),
    [READ_AGENDA]: json(OK, AGENDA),
    [READ_LIMITS]: json(OK, SETTINGS),
    [READ_POLICIES]: json(OK, POLICIES),
    [READ_SERVICES]: json(OK, { items: [FLASH, LONG, OLD] }),
    [READ_CALENDAR]: json(OK, CALENDAR_OFF),
    "GET /me": json(SERVER_ERROR, {}),
    ...routes,
  });
  return { ...renderAsMember(role, AgendaSettingsPage, `/app/agenda/settings${search}`), seen };
}

function show(role: Parameters<typeof renderAsMember>[0], routes?: Routes): SeenRequest[] {
  return openSettings(role, routes).seen;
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
  READ_POLICIES,
  READ_SERVICES,
  SAVE_POLICIES,
  SAVE_OWN,
  SAVE_OTHER,
  ADD_BLOCK,
  REMOVE_BLOCK,
  TUESDAY,
  MONDAY,
  NOW,
  agendaWith,
  pinClock,
  when,
  DAY_MS,
  openSettings,
  show,
  panel,
  choose,
  setTime,
  typeIn,
  times,
  typeTimeOff,
  ONLY_OWN,
};
