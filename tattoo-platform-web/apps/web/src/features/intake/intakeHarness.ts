import type { RouterHistory } from "@tanstack/react-router";
import { act, fireEvent, screen } from "@testing-library/react";

import type { AppLocale } from "@/features/i18n/locale.ts";
import { setLocale } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { answered } from "./answersFixture.ts";
import type { PublicIntake } from "./decline.ts";
import type { IntakeDraft } from "./draftStorage.ts";
import { EMPTY_DRAFT, writeDraft } from "./draftStorage.ts";
import { loadSendIntake, PAGES, PATH, STUDIO, STUDIO_TEXT } from "./harnessPages.ts";

// The whole page, on a real router and draft, against a stubbed API.

const STUDIO_NAME = "Estúdio Tinta Demo";
const INTAKE = "GET /public/studios/demo/intake";
const VISITOR = "GET /public/studios/demo/visitor";
const SESSIONS = "POST /public/studios/demo/intake/sessions";
/** What the studio's page waits for before it shows. */
const STUDIO_DATA = "GET /public/studios/demo";
const SUBMIT = "POST /public/studios/demo/intakes";
const OK = 200;
const CREATED = 201;
const SETTLE_MS = 20;
const MINIMUM = 6000;

const RULES: PublicIntake = {
  studioName: STUDIO_NAME,
  locale: "pt-PT",
  styles: [],
  excludedZones: ["fingers"],
  acceptsCoverUps: false,
  minSessionCents: MINIMUM,
  budgetOptionsCents: [],
  currency: "EUR",
  replyDays: 2,
  chat: false,
  guests: [],
};

const KNOWN = json(OK, { known: true, firstName: "Ana", consent: "granted" });

function rules(patch: Partial<PublicIntake> = {}): Handler {
  return json(OK, { ...RULES, ...patch });
}

function refuse(status: number, code: string): Handler {
  return json(status, { code, message: "x" });
}

async function settle(): Promise<void> {
  await act(async () => {
    await pause(SETTLE_MS);
  });
}

interface Visit {
  seen: SeenRequest[];
  history: RouterHistory;
}

/** Opens `path`, for a visitor the studio does not know unless `routes` say otherwise. */
function openAt(path: string, routes: Routes = {}): Visit {
  const seen = stubApi({
    [INTAKE]: rules(),
    [VISITOR]: json(OK, { known: false, consent: "unasked" }),
    [SESSIONS]: json(CREATED, { token: "tok", expiresAt: "2026-12-29T10:00:00Z" }),
    [SUBMIT]: json(CREATED, { replyDays: 2 }),
    [STUDIO_DATA]: json(OK, {}),
    ...routes,
  });
  const { history } = renderRoutes(PAGES, path);
  return { seen, history };
}

/** Opens the form at `hash`, with nothing behind it in the browser's history. */
function visit(routes: Routes = {}, hash = ""): SeenRequest[] {
  return openAt(`${PATH}${hash}`, routes).seen;
}

/** Opens the form from the studio's page, which stays behind it in the browser's history. */
async function visitFromStudio(routes: Routes = {}): Promise<Visit> {
  const visited = openAt(STUDIO, routes);
  await screen.findByText(STUDIO_TEXT);
  act(() => {
    visited.history.push(PATH);
  });
  return visited;
}

/** The browser's own back (-1) or forward (1). */
async function travel(history: RouterHistory, steps: number): Promise<void> {
  act(() => {
    history.go(steps);
  });
  await settle();
}

/** Another language, chosen in the page's footer. */
async function speak(locale: AppLocale): Promise<void> {
  act(() => {
    setLocale(locale);
  });
  await settle();
}

/** Leaves a finished draft in the browser, as an earlier visit would, but for `patch`. */
function keepDraft(patch: Partial<IntakeDraft> = {}): void {
  writeDraft("demo", { ...EMPTY_DRAFT, ...answered(MINIMUM), ...patch });
}

function type(label: string, value: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

/** Chooses `option` in the group of chips called `group`. */
function choose(group: string, option: string): void {
  const chips = [...screen.getByRole("radiogroup", { name: group }).querySelectorAll("[role=radio]")];
  fireEvent.click(chips.find(({ textContent }) => textContent === option) ?? document.body);
}

function press(name: string): void {
  fireEvent.click(screen.getByRole("button", { name }));
}

function next(): void {
  press(m.intake_next());
}

/** Waits for the screen called `title`: its heading, whatever the step says before it. */
async function on(title: string): Promise<HTMLElement> {
  // The page asks for it as the form opens. Here it is also waited for, so that "Enviar" sends at once.
  await loadSendIntake();
  return screen.findByRole("heading", { level: 1, name: new RegExp(`${title}$`, "u") });
}

function bodies(seen: readonly SeenRequest[], route: string): unknown[] {
  return seen.filter(({ key }) => key === route).map(({ body }) => body);
}

export {
  bodies,
  choose,
  INTAKE,
  keepDraft,
  KNOWN,
  next,
  on,
  openAt,
  PATH,
  press,
  refuse,
  rules,
  SESSIONS,
  settle,
  speak,
  STUDIO,
  STUDIO_DATA,
  STUDIO_NAME,
  SUBMIT,
  travel,
  type,
  visit,
  visitFromStudio,
  VISITOR,
};
