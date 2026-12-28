import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { vi } from "vite-plus/test";

import type { AppLocale } from "@/features/i18n/locale.ts";
import { LOCALE_STORAGE_KEY, setLocale } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { APPOINTMENT, NOW, OFFER, SLOTS, STUDIO_NAME, TOKEN, WEDNESDAY_TEN } from "./bookingFixtures.ts";
import { BookHarness, ManageHarness } from "./HarnessPages.tsx";

// The whole pages, on a real router, against a stubbed API.

const BOOKING = "GET /public/studios/demo/booking";
const INTAKE = "GET /public/studios/demo/intake";
const VISITOR = "GET /public/studios/demo/visitor";
const SLOTS_READ = "GET /public/studios/demo/booking/slots";
const REQUEST = "POST /public/studios/demo/bookings";
const STUDIO = "GET /public/studios/demo";
const MANAGE = `GET /public/studios/demo/bookings/${TOKEN}`;
const CANCEL = `POST /public/studios/demo/bookings/${TOKEN}/cancel`;
const FORM_READ = `GET /public/studios/demo/bookings/${TOKEN}/form`;
const FORM_SEND = `PUT /public/studios/demo/bookings/${TOKEN}/form`;
const OK = 200;
const CREATED = 201;
const SETTLE_MS = 20;

/** Answers `first` until `turn` gives another answer: a read runs twice in StrictMode, so it cannot be counted. */
function turning(first: Handler): { handler: Handler; turn: (next: Handler) => void } {
  let current = first;
  return {
    handler: (request) => current(request),
    turn: (next) => {
      current = next;
    },
  };
}

const KNOWN = json(OK, { known: true, firstName: "Ana", consent: "granted" });

function refuse(status: number, code: string): Handler {
  return json(status, { code, message: "x" });
}

function offer(patch: Partial<typeof OFFER> = {}): Handler {
  return json(OK, { ...OFFER, ...patch });
}

function appointment(patch: Partial<typeof APPOINTMENT> = {}): Handler {
  return json(OK, { ...APPOINTMENT, ...patch });
}

async function settle(): Promise<void> {
  await act(async () => {
    await pause(SETTLE_MS);
  });
}

const DEFAULTS: Routes = {
  [BOOKING]: offer(),
  [INTAKE]: json(OK, { studioName: STUDIO_NAME, privacyText: "Guardamos o teu contacto um ano." }),
  [VISITOR]: json(OK, { known: false, consent: "unasked" }),
  // Free times only on the first days, as with a studio booked out after that.
  [SLOTS_READ]: (request) =>
    Response.json({ slots: new URL(request.url).searchParams.get("from") === "2027-01-04" ? SLOTS : [] }),
  [REQUEST]: json(CREATED, { token: TOKEN, expiresAt: WEDNESDAY_TEN }),
  [STUDIO]: json(OK, { name: STUDIO_NAME }),
  [MANAGE]: appointment(),
};

/** Opens the form, of the service bookable online unless `search` names another. */
async function openForm(routes: Routes = {}, search = ""): Promise<SeenRequest[]> {
  globalThis.history.replaceState(undefined, "", `/demo/book${search}`);
  const seen = stubApi({ ...DEFAULTS, ...routes });
  renderRoutes({ "/demo/book": BookHarness }, "/demo/book");
  await screen.findByRole("heading", { level: 1 });
  await settle();
  return seen;
}

/** Opens a session's private link. */
async function openLink(routes: Routes = {}): Promise<SeenRequest[]> {
  // The page's lazy parts, here already: how long a chunk takes to load is not what these tests are about.
  await Promise.all([import("./CancelBooking.tsx"), import("./SessionForm.tsx")]);
  const seen = stubApi({ ...DEFAULTS, ...routes });
  renderRoutes({ "/demo/manage": ManageHarness }, "/demo/manage");
  await screen.findByRole("heading", { level: 1 });
  await settle();
  return seen;
}

/** Another language, chosen in the page's footer. */
async function speak(locale: AppLocale): Promise<void> {
  act(() => {
    setLocale(locale);
  });
  await settle();
}

function type(label: string, value: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

/** The names of the chips in the group called `group`; empty while it is not there. */
function chips(group: string): string[] {
  const field = screen.queryByRole("radiogroup", { name: group });
  return [...(field?.querySelectorAll("[role=radio]") ?? [])].map(({ textContent }) =>
    textContent.replaceAll(/\s/gu, " "),
  );
}

function choose(group: string, option: string): void {
  const field = screen.getByRole("radiogroup", { name: group });
  const chip = [...field.querySelectorAll("[role=radio]")].find(
    ({ textContent }) => textContent.replaceAll(/\s/gu, " ") === option,
  );
  if (chip === undefined) {
    throw new Error(`no chip ${option} in ${group}`);
  }
  fireEvent.click(chip);
}

async function press(name: string): Promise<void> {
  fireEvent.click(screen.getByRole("button", { name }));
  await settle();
}

/** Chooses the first day there is, and ten o'clock. */
function chooseTime(): void {
  const [day = ""] = chips(m.book_day_label());
  choose(m.book_day_label(), day);
  choose(m.book_time_label(), "10:00");
}

/** Chooses a time, and types who asks. */
function fill(): void {
  chooseTime();
  type(m.intake_name_label(), "Marta Sol");
  type(m.book_email_label(), "marta@exemplo.test");
  type(m.book_note_label(), "No pulso.");
}

function bodies(seen: readonly SeenRequest[]): unknown[] {
  return seen.filter(({ key }) => key === REQUEST).map(({ body }) => body);
}

/** The first days of the periods whose free times were asked for. */
function reads(seen: readonly SeenRequest[]): (string | null)[] {
  const asked = seen.filter(({ key }) => key === SLOTS_READ).map(({ query }) => new URLSearchParams(query).get("from"));
  return [...new Set(asked)];
}

/** A visitor in Lisbon, on a Monday morning, who reads Portuguese. */
function setUp(): void {
  localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
  setHostZone("Europe/Lisbon");
}

function tearDown(): void {
  cleanup();
  setLocale("pt-PT");
  vi.useRealTimers();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
  restoreHostZone();
}

function describedBy(control: HTMLElement): string | null | undefined {
  return document.querySelector(`[id="${control.getAttribute("aria-describedby")}"]`)?.textContent;
}

/** The words of what has the focus. */
function focused(): string | null | undefined {
  return document.activeElement?.textContent;
}

/** What is said under the field called `label`. */
function saysField(label: string): string | null | undefined {
  return describedBy(screen.getByLabelText(label));
}

/** What is said under the group of chips called `label`. */
function saysGroup(label: string): string | null | undefined {
  return describedBy(screen.getByRole("radiogroup", { name: label }));
}

function title(): string | null {
  return screen.getByRole("heading", { level: 1 }).textContent;
}

function valueOf(label: string): string | undefined {
  const field = screen.getByLabelText(label);
  return field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement ? field.value : undefined;
}

/** Fills the field no person sees, as a program would; the field itself. */
function spring(text: string): HTMLInputElement {
  const trap = document.querySelector<HTMLInputElement>("[aria-hidden=true] input");
  if (trap === null) {
    throw new Error("no field for programs");
  }
  trap.value = text;
  return trap;
}

/** The note about whose clocks the times are, for a studio in Lisbon. */
function zoneNote(): string {
  const zone = m.book_zone_lisbon();
  return m.book_zone_note({ zone });
}

export {
  appointment,
  bodies,
  BOOKING,
  CANCEL,
  chips,
  choose,
  chooseTime,
  fill,
  focused,
  FORM_READ,
  FORM_SEND,
  INTAKE,
  KNOWN,
  MANAGE,
  offer,
  openForm,
  openLink,
  press,
  reads,
  refuse,
  REQUEST,
  saysField,
  saysGroup,
  settle,
  setUp,
  SLOTS_READ,
  speak,
  spring,
  STUDIO,
  tearDown,
  title,
  turning,
  type,
  valueOf,
  VISITOR,
  zoneNote,
};
