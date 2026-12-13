import { readFileSync } from "node:fs";

import { AxeBuilder } from "@axe-core/playwright";
import type { APIRequestContext, BrowserContextOptions, Page } from "@playwright/test";
import { expect } from "@playwright/test";

const LOCALES = ["pt-PT", "en", "es"] as const;
type Locale = (typeof LOCALES)[number];

/** A message by key, `{name}` placeholders filled, as Paraglide renders it. Throws on a missing key. */
type Copy = (key: string, values?: Readonly<Record<string, string>>) => string;

const DEMO_OWNER = "demo@estudio.test";
const LINK = /http:\/\/localhost:5173\/auth\/verify\?token=[\w-]+/u;
const PLACEHOLDER = /\{(?<name>\w+)\}/gu;
/** React Aria's LiveAnnouncer delays a page's first announcement by 100 ms; this adds a margin. */
const FIRST_ANNOUNCEMENT_MS = 150;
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

/**
 * Waits, polling every frame, until no finite animation is running. Mid-entrance a sheet or scrim
 * is partly transparent and axe would measure those colours. Infinite ones (skeleton pulse) never
 * finish and are ignored. This cannot see an entrance that has not started yet: React Aria sets
 * `data-entering` a few frames after mounting, so specs that open a sheet before axe also run
 * under reduced motion, where the sheet is instant (DESIGN.md section 10).
 */
async function animationsSettled(page: Page): Promise<void> {
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every(
        (animation) =>
          animation.playState !== "running" || animation.effect?.getComputedTiming().iterations === Infinity,
      ),
  );
}

/**
 * Waits until React Aria's live announcer holds no announcement of an element that is gone. A pending
 * button announces itself by `aria-labelledby` (a `role="img"` node in a visually hidden log, removed
 * after 7 s); when saving navigates away, that button unmounts first and axe would read the leftover
 * node as an image without a name. The page's first announcement lands 100 ms after it is made (React
 * Aria waits for the log to attach, for Safari), so a page that settles faster is given that long first.
 */
async function announcementsSettled(page: Page): Promise<void> {
  await page.waitForTimeout(FIRST_ANNOUNCEMENT_MS);
  await page.waitForFunction(() =>
    [...document.querySelectorAll("[aria-live] [role=img][aria-labelledby]")].every((node) =>
      (node.getAttribute("aria-labelledby") ?? "")
        .split(" ")
        .every((id) => document.querySelector(`#${CSS.escape(id)}`) !== null),
    ),
  );
}

/** Serious and critical axe violations against WCAG 2.2 A and AA, as `id: help (n nodes)`. */
async function seriousViolations(page: Page): Promise<string[]> {
  await animationsSettled(page);
  await announcementsSettled(page);
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"])
    .analyze();
  return results.violations
    .filter((violation) => violation.impact === "serious" || violation.impact === "critical")
    .map((violation) => `${violation.id}: ${violation.help} (${violation.nodes.length} nodes)`);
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

/** Types an ISO date into a React Aria date field, segment by segment, in whatever order the locale shows them. */
async function typeDate(page: Page, label: string, iso: string): Promise<void> {
  const [year = "", month = "", day = ""] = iso.split("-");
  const parts: Readonly<Record<string, string>> = { year, month, day };
  const segments = await page.getByRole("group", { name: label }).getByRole("spinbutton").all();
  const types = await Promise.all(segments.map(async (segment) => (await segment.getAttribute("data-type")) ?? ""));
  for (const [index, segment] of segments.entries()) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- keystrokes reach one segment at a time, in order
    await segment.pressSequentially(parts[types[index] ?? ""] ?? "");
  }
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
 * The navigation's links. On a phone they live in the menu sheet: opens it, reads them, and closes it.
 * From `lg` up they sit in the sidebar.
 */
async function navLinks(page: Page, say: Copy): Promise<string[]> {
  const nav = page.getByRole("navigation", { name: say("shell_nav_label") });
  const menu = page.getByRole("button", { name: say("shell_menu_open") });
  // One of the two, never both: the menu button below `lg`, the sidebar's navigation from there up.
  await expect(menu.or(nav)).toBeVisible();
  if (!(await menu.isVisible())) {
    return nav.getByRole("link").allTextContents();
  }
  await menu.click();
  await expect(nav).toBeVisible();
  const links = await nav.getByRole("link").allTextContents();
  await page.getByRole("button", { name: say("shell_menu_close") }).click();
  await expect(nav).toHaveCount(0);
  return links;
}

type MaybeOptions = { [Key in keyof BrowserContextOptions]?: BrowserContextOptions[Key] | undefined };

/** A test's own context options, for a second context (another user); the unset ones are left out. */
function contextOptions(options: MaybeOptions): BrowserContextOptions {
  return Object.fromEntries(Object.entries(options).filter(([, value]) => value !== undefined));
}

export type { Copy, Locale, Outbox };
export {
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
  seriousViolations,
  signIn,
  studioDay,
  switcher,
  switchStudio,
  typeDate,
};
