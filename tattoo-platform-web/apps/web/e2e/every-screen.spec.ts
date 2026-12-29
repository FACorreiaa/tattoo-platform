import { readdirSync } from "node:fs";

import type { BrowserContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import type { Studio } from "./fixtures/images.ts";
import { deleteAllPosts, landscapeJpeg, publishPost, signedInStudio } from "./fixtures/images.ts";
import { expectKeyboard, expectStill } from "./keyboard.ts";
import { checkScreen } from "./reflow.ts";
import { bookableService, clientIdByName, contextOptions, copy, signIn } from "./support.ts";

// Every screen, opened once: axe in each theme and mode, and nothing sticking out on the smallest phone at twice
// the text size. A new route fails the first test until it is listed here. One owner sign-in for the file.

const say = copy("pt-PT");
const RUN = Date.now().toString(36);
/** Two dozen screens, each read by axe in every theme and mode. */
const SWEEP_MS = 300_000;

/** The screens that need a journey to open: the spec that has one checks them there. */
const ELSEWHERE: Readonly<Record<string, string>> = {
  "$slug.booking.$token.index": "booking.spec.ts",
  "app.agenda.$appointmentId": "agenda.spec.ts",
  "app.intakes.$intakeId": "intakes.spec.ts",
  "u.$token": "campaigns.spec.ts",
};
/** Not screens: what surrounds them. */
const LAYOUTS = new Set(["__root", "app"]);

const PUBLIC_SCREENS: Readonly<Record<string, string>> = {
  index: "/",
  login: "/login",
  "auth.verify": "/auth/verify",
  "$slug.index": "/demo",
  "$slug.p.$postId": "/demo/p/{post}",
  "$slug.intake": "/demo/intake",
  "$slug.book": "/demo/book?service=any",
  "$slug.poll.$pollId": "/demo/poll/{poll}",
};
const CONSOLE_SCREENS: Readonly<Record<string, string>> = {
  "app.index": "/app",
  "app.agenda.index": "/app/agenda",
  "app.agenda.new": "/app/agenda/new",
  "app.agenda.settings": "/app/agenda/settings",
  "app.campaigns.index": "/app/campaigns",
  "app.campaigns.new": "/app/campaigns/new",
  "app.campaigns.$campaignId.index": "/app/campaigns/{campaign}",
  "app.campaigns.$campaignId.queue": "/app/campaigns/{campaign}/queue",
  "app.clients.index": "/app/clients",
  "app.clients.$clientId": "/app/clients/{client}",
  "app.clients.new": "/app/clients/new",
  "app.guests": "/app/guests",
  "app.insights": "/app/insights",
  "app.intakes.index": "/app/intakes",
  "app.polls.index": "/app/polls",
  "app.polls.$pollId": "/app/polls/{poll}",
  "app.portfolio.index": "/app/portfolio",
  "app.portfolio.$postId": "/app/portfolio/{post}",
  "app.portfolio.new": "/app/portfolio/new",
  "app.services": "/app/services",
  "app.studio": "/app/studio",
  "app.styles": "/app/styles",
  "app.vip.index": "/app/vip",
  "app.vip.tiers": "/app/vip/tiers",
};

const made: { owner?: BrowserContext; studio?: Studio; ids: Record<string, string> } = { ids: {} };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** The id of what `POST /api/{path}` makes. */
async function create({ request, headers }: Studio, path: string, data: unknown): Promise<string> {
  const response = await request.post(`/api/${path}`, { headers, data });
  const body: unknown = await response.json().catch(() => undefined);
  const id = isRecord(body) ? body["id"] : undefined;
  if (!response.ok() || typeof id !== "string") {
    throw new Error(`POST /${path} answered ${response.status()}: ${JSON.stringify(body)}`);
  }
  return id;
}

/** Opens a screen of the list and checks it once its heading is there. */
async function check(page: Page, address: string): Promise<void> {
  await page.goto(address.replaceAll(/\{(?<name>\w+)\}/gu, (_all, name: string) => made.ids[name] ?? ""));
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  await page.waitForLoadState("networkidle");
  await checkScreen(page, address);
  await expectStill(page, address);
  await expectKeyboard(page, address);
}

test.beforeAll(async ({ browser }, testInfo) => {
  testInfo.setTimeout(120_000);
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  const studio = await signedInStudio(page.request);
  made.studio = studio;
  await deleteAllPosts(studio);
  const images = [{ jpeg: await landscapeJpeg(page, 200, "E") }];
  const post = await publishPost(studio, { title: `Todos os ecrãs ${RUN}`, caption: "Uma legenda.", images });
  const poll = await create(studio, "polls", {
    question: `Qual destes desenhos preferes para o próximo flash? (${RUN})`,
    options: [{ label: "Serpente enrolada" }, { label: "Peónia com sombreado" }],
  });
  await studio.request.post(`/api/polls/${poll}/open`, { headers: studio.headers });
  const campaign = await create(studio, "campaigns", {
    name: `Todos os ecrãs ${RUN}`,
    kind: "promo",
    channel: "whatsapp",
    audience: { tierIds: [], includeUntiered: true },
    body: "Olá {name}! Temos novidades no {studio}.",
  });
  const service = await bookableService(page.request);
  made.ids = { post, poll, campaign, service, client: await clientIdByName(page.request, "Vasco Antunes") };
  await page.close();
});

test.afterAll(async () => {
  if (made.studio !== undefined) {
    await deleteAllPosts(made.studio);
  }
  await made.owner?.close();
});

test("no screen is left out", () => {
  const routes = readdirSync(new URL("../src/routes", import.meta.url)).map((file) => file.replace(/\.tsx$/u, ""));
  const listed = { ...PUBLIC_SCREENS, ...CONSOLE_SCREENS, ...ELSEWHERE };
  expect(routes.filter((route) => !LAYOUTS.has(route)).toSorted()).toStrictEqual(Object.keys(listed).toSorted());
});

/** One screen after another, all of them: what is wrong with one does not hide the next. */
async function checkAll(page: Page, addresses: readonly string[]): Promise<void> {
  for (const address of addresses) {
    // oxlint-disable-next-line no-await-in-loop -- one page, one screen after another
    await test.step(address, () => check(page, address));
  }
}

test("a visitor's screens", async ({ page }) => {
  test.setTimeout(SWEEP_MS);
  await checkAll(page, Object.values(PUBLIC_SCREENS));
});

test("the owner's screens", async () => {
  test.setTimeout(SWEEP_MS);
  const page = await made.owner?.newPage();
  if (page === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  await checkAll(page, Object.values(CONSOLE_SCREENS));
  await page.close();
});
