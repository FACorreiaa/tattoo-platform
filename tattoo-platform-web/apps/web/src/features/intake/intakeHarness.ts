import { act, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { createElement } from "react";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { answered } from "./answersFixture.ts";
import type { PublicIntake } from "./decline.ts";
import type { IntakeDraft } from "./draftStorage.ts";
import { EMPTY_DRAFT, writeDraft } from "./draftStorage.ts";
import { IntakePage } from "./IntakePage.tsx";

// The whole page, on a real router and draft, against a stubbed API.

const STUDIO_NAME = "Estúdio Tinta Demo";
const INTAKE = "GET /public/studios/demo/intake";
const VISITOR = "GET /public/studios/demo/visitor";
const SESSIONS = "POST /public/studios/demo/intake/sessions";
const SUBMIT = "POST /public/studios/demo/intakes";
const PATH = "/demo/intake";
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
  currency: "EUR",
  replyDays: 2,
  chat: false,
};

const KNOWN = json(OK, { known: true, firstName: "Ana", consent: "granted" });

function rules(patch: Partial<PublicIntake> = {}): Handler {
  return json(OK, { ...RULES, ...patch });
}

function refuse(status: number, code: string): Handler {
  return json(status, { code, message: "x" });
}

function Page(): ReactElement {
  return createElement(IntakePage, { slug: "demo" });
}

function Studio(): string {
  return "studio";
}

/** Opens the page at `hash`, for a visitor the studio does not know unless `routes` say otherwise. */
function visit(routes: Routes = {}, hash = ""): SeenRequest[] {
  const seen = stubApi({
    [INTAKE]: rules(),
    [VISITOR]: json(OK, { known: false, consent: "unasked" }),
    [SESSIONS]: json(CREATED, { token: "tok", expiresAt: "2026-12-29T10:00:00Z" }),
    [SUBMIT]: json(CREATED, { replyDays: 2 }),
    ...routes,
  });
  renderRoutes({ [PATH]: Page, "/demo": Studio }, `${PATH}${hash}`);
  return seen;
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
function on(title: string): Promise<HTMLElement> {
  return screen.findByRole("heading", { level: 1, name: new RegExp(`${title}$`, "u") });
}

async function settle(): Promise<void> {
  await act(async () => {
    await pause(SETTLE_MS);
  });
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
  press,
  refuse,
  rules,
  SESSIONS,
  settle,
  STUDIO_NAME,
  SUBMIT,
  type,
  visit,
  VISITOR,
};
