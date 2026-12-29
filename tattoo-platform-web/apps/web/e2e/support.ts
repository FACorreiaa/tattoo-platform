import { readFileSync } from "node:fs";

import type { APIRequestContext, BrowserContextOptions, Page } from "@playwright/test";
import { expect } from "@playwright/test";

const LOCALES = ["pt-PT", "en", "es"] as const;
type Locale = (typeof LOCALES)[number];

/** A message by key, `{name}` placeholders filled, as Paraglide renders it. Throws on a missing key. */
type Copy = (key: string, values?: Readonly<Record<string, string>>) => string;

const DEMO_OWNER = "demo@estudio.test";
/** On whichever port the web app runs. */
const LINK = /https?:\/\/localhost:\d+\/auth\/verify\?token=[\w-]+/u;
const PLACEHOLDER = /\{(?<name>\w+)\}/gu;
/** Campaign mail is sent by a background job; the Phase 1 exit criterion gives it 10 s. */
const CAMPAIGN_MAIL_MS = 10_000;

function isCatalogue(value: unknown): value is Readonly<Record<string, string>> {
  return typeof value === "object" && value !== null && Object.values(value).every((text) => typeof text === "string");
}

/** A locale's messages, read from the same JSON the app compiles. */
function copy(locale: Locale): Copy {
  const parsed: unknown = JSON.parse(readFileSync(new URL(`../messages/${locale}.json`, import.meta.url), "utf8"));
  if (!isCatalogue(parsed)) {
    throw new TypeError(`messages/${locale}.json is not a flat catalogue`);
  }
  return (key, values = {}) => {
    const text = parsed[key];
    if (text === undefined) {
      throw new Error(`messages/${locale}.json has no "${key}"`);
    }
    return text.replaceAll(PLACEHOLDER, (_match, name: string) => values[name] ?? "");
  };
}

interface Outbox {
  subject: string;
  text: string;
  /** Extra mail headers, such as `List-Unsubscribe` on a campaign email; `{}` when none. */
  headers: Readonly<Record<string, string>>;
}

function isOutbox(value: unknown): value is Outbox {
  return (
    typeof value === "object" &&
    value !== null &&
    "subject" in value &&
    "text" in value &&
    "headers" in value &&
    typeof value.headers === "object" &&
    value.headers !== null
  );
}

/** The last email the dev API "sent" to `email`, or undefined if there is none. */
async function latestEmail(request: APIRequestContext, email: string): Promise<Outbox | undefined> {
  const response = await request.get(`/api/dev/outbox/latest?email=${encodeURIComponent(email)}`);
  if (response.status() === 404) {
    return undefined;
  }
  const body: unknown = await response.json();
  if (!response.ok() || !isOutbox(body)) {
    throw new Error(`GET /dev/outbox/latest answered ${response.status()}`);
  }
  return body;
}

/**
 * Waits up to 5 s for an email to `email` that differs from `before` (the API sends asynchronously),
 * and returns it with the sign-in link it carries.
 */
async function nextEmail(
  request: APIRequestContext,
  email: string,
  before: Outbox | undefined,
): Promise<Outbox & { link: string }> {
  const fresh = async (): Promise<Outbox | undefined> => {
    const latest = await latestEmail(request, email);
    return latest === undefined || latest.text === before?.text ? undefined : latest;
  };
  await expect.poll(fresh, { timeout: 5000, intervals: [100, 200, 400] }).toBeDefined();
  const received = await fresh();
  const link = LINK.exec(received?.text ?? "")?.[0];
  if (received === undefined || link === undefined) {
    throw new Error(`no sign-in link in the email to ${email}`);
  }
  return { ...received, link };
}

/**
 * Waits up to 10 s, the campaign exit criterion, for the latest email to `email` to have `subject`. The
 * outbox keeps every run's mail, so callers make the subject unique to the run.
 */
async function emailWithSubject(request: APIRequestContext, email: string, subject: string): Promise<Outbox> {
  const matching = async (): Promise<Outbox | undefined> => {
    const latest = await latestEmail(request, email);
    return latest?.subject === subject ? latest : undefined;
  };
  await expect
    .poll(matching, { timeout: CAMPAIGN_MAIL_MS, intervals: [250, 500, 1000], message: `mail to ${email}` })
    .toBeDefined();
  const received = await matching();
  if (received === undefined) {
    throw new Error(`no "${subject}" mail to ${email}`);
  }
  return received;
}

/** Opens a sign-in link and presses sign in, as its owner does: the page sends nothing until then. */
async function followLink(page: Page, say: Copy, link: string): Promise<void> {
  await page.goto(link);
  await page.getByRole("button", { name: say("verify_sign_in") }).click();
}

/** Asks for a link on `/login` as `email` and follows it; ends on the page the link leads to. */
async function signIn(page: Page, say: Copy, email = DEMO_OWNER): Promise<string> {
  const before = await latestEmail(page.request, email);
  await page.goto("/login");
  await page.getByLabel(say("login_email_label")).fill(email);
  await page.getByRole("button", { name: say("login_submit") }).click();
  const { link } = await nextEmail(page.request, email, before);
  await followLink(page, say, link);
  return link;
}

const STUDIO_ZONE = "Europe/Lisbon";
const DAY_MS = 86_400_000;

/** Today plus `offset` days, as an ISO date in the demo studio's time zone, the one the API counts days in. */
function studioDay(offset: number): string {
  const today = new Intl.DateTimeFormat("en-CA", { timeZone: STUDIO_ZONE }).format(new Date());
  return new Date(Date.parse(`${today}T00:00:00Z`) + offset * DAY_MS).toISOString().slice(0, 10);
}

/** Fills the native date input labelled `label` with an ISO day (`2027-01-12`), as the browser's picker does. */
async function typeDate(page: Page, label: string, iso: string): Promise<void> {
  await page.getByLabel(label, { exact: true }).fill(iso);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** The id of the signed-in studio's client named exactly `name`, found through `GET /clients?q=`. */
async function clientIdByName(request: APIRequestContext, name: string): Promise<string> {
  const response = await request.get(`/api/clients?q=${encodeURIComponent(name)}`);
  const body: unknown = await response.json();
  const items: unknown[] = isRecord(body) && Array.isArray(body["items"]) ? body["items"] : [];
  const found = items.find((item) => isRecord(item) && item["name"] === name);
  const id = isRecord(found) ? found["id"] : undefined;
  if (typeof id !== "string") {
    throw new TypeError(`the studio has no client named ${name}`);
  }
  return id;
}

/** A campaign's message counts by status (`{queued, sent, skipped, failed}`), from `GET /campaigns/{id}`. */
async function campaignCounts(request: APIRequestContext, id: string): Promise<unknown> {
  const response = await request.get(`/api/campaigns/${id}`);
  const body: unknown = await response.json();
  return isRecord(body) ? body["counts"] : undefined;
}

/** The studio switcher's button while `studio` is the active one. */
function switcher(page: Page, say: Copy, studio: string): ReturnType<Page["getByRole"]> {
  return page.getByRole("button", { name: say("switcher_trigger", { studio }) });
}

/** Opens the studio menu and chooses `to`; ends once the console shows it. */
async function switchStudio(page: Page, say: Copy, { from, to }: { from: string; to: string }): Promise<void> {
  await switcher(page, say, from).click();
  await page.getByRole("menuitemradio", { name: to }).click();
  await expect(switcher(page, say, to)).toBeVisible();
}

/**
 * The navigation's links, in order. On a phone the everyday ones are the tabs at the foot and the rest sit
 * behind "Mais": opens it, reads them, and closes it. From `lg` up they are all in the sidebar.
 */
async function navLinks(page: Page, say: Copy): Promise<string[]> {
  const nav = page.getByRole("navigation", { name: say("shell_nav_label") });
  await expect(nav).toBeVisible();
  const links = await nav.getByRole("link").allTextContents();
  const more = nav.getByRole("button", { name: say("nav_more") });
  if (!(await more.isVisible())) {
    return links;
  }
  await more.click();
  const sheet = page.getByRole("dialog", { name: say("nav_more") });
  await expect(sheet).toBeVisible();
  const rest = await sheet.getByRole("link").allTextContents();
  await sheet.getByRole("button", { name: say("shell_menu_close") }).click();
  await expect(sheet).toHaveCount(0);
  return [...links, ...rest];
}

type MaybeOptions = { [Key in keyof BrowserContextOptions]?: BrowserContextOptions[Key] | undefined };

/** A test's own context options, for a second context (another user); the unset ones are left out. */
function contextOptions(options: MaybeOptions): BrowserContextOptions {
  return Object.fromEntries(Object.entries(options).filter(([, value]) => value !== undefined));
}

/** The id of the first service that a visitor can book at the demo studio. */
async function bookableService(request: APIRequestContext): Promise<string> {
  const response = await request.get("/api/public/studios/demo/booking");
  const body: unknown = await response.json();
  const id = /"services":\[\{[^}]*"id":"(?<id>[\w-]+)"/u.exec(JSON.stringify(body))?.groups?.["id"];
  if (id === undefined) {
    throw new Error(`the demo studio has nothing to book: GET /booking answered ${response.status()}`);
  }
  return id;
}

export type { Copy, Locale, Outbox };
export {
  bookableService,
  campaignCounts,
  clientIdByName,
  contextOptions,
  copy,
  DEMO_OWNER,
  emailWithSubject,
  followLink,
  LOCALES,
  latestEmail,
  navLinks,
  nextEmail,
  signIn,
  studioDay,
  switcher,
  switchStudio,
  typeDate,
};
