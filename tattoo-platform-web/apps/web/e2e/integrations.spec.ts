import type { Locator, Page, Route } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { copy, signIn, studioDay } from "./support.ts";

// An artist's own Google Calendar, on a phone, against the API's fake one: everybody who connects has the same three
// calendars, and "Pessoal" is busy on weekdays from 10:00 to 12:00. What the fake cannot be told over HTTP (a
// permission left out, an access that ended) is answered by the test itself.
const say = copy("pt-PT");
const ACCOUNT = "principal@example.com";
const PERSONAL = { id: "pessoal@example.com", name: "Pessoal", selected: true };
const FREE_AGAIN = "12:00";
const SETTINGS = "/app/agenda/settings";
const CONNECTION = /\/api\/agenda\/calendar$/u;
const CALENDARS = /\/api\/agenda\/calendar\/calendars$/u;
const SERVER_ERROR = 500;
/** The card looks again every 5 s for what a job is still making. */
const JOB_MS = 20_000;
/** From when, and for how many days, free times are read: past any notice the studio asks for. */
const FROM_DAY = 3;
const DAYS_READ = 14;
/** The demo owner works from Tuesday, and "Pessoal" is busy until Friday: from Sunday, 0. */
const TUESDAY = 2;
const FRIDAY = 5;

test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 });
// Puts the studio's sessions back, and leaves no calendar connected, whether or not the test passed.
test.afterAll(reseed);

/** The page fits the phone, and axe finds nothing serious in either mode. */
async function check(page: Page, what: string): Promise<void> {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide, `${what} does not scroll sideways`).toBe(0);
  expect(await seriousViolations(page), `axe on ${what}`).toStrictEqual([]);
}

function card(page: Page): Locator {
  return page.getByRole("region", { name: say("calendar_title"), exact: true });
}

function cardButton(page: Page, key: string): Locator {
  return card(page).getByRole("button", { name: say(key), exact: true });
}

async function expectFocusOnCard(page: Page): Promise<void> {
  await expect(page.getByRole("heading", { name: say("calendar_title"), exact: true })).toBeFocused();
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

async function read(page: Page, path: string): Promise<Record<string, unknown>> {
  const response = await page.request.get(path);
  const body: unknown = await response.json();
  if (!response.ok() || !isRecord(body)) {
    throw new Error(`GET ${path} answered ${response.status()}`);
  }
  return body;
}

/** The id of the first of `items`, or of the one with that name. */
function idIn(items: unknown, name?: string): string {
  const list: unknown[] = Array.isArray(items) ? items : [];
  const found = list.find((item) => isRecord(item) && (name === undefined || item["name"] === name));
  const id = isRecord(found) ? found["id"] : undefined;
  if (typeof id !== "string") {
    throw new TypeError(`no ${name ?? "item"} in the answer`);
  }
  return id;
}

/** The times a visitor can book, in the studio's zone, by day: "2027-01-12" has "10:00", "10:15"… */
async function freeTimes(page: Page): Promise<Map<string, string[]>> {
  const { services, artists } = await read(page, "/api/public/studios/demo/booking");
  const query = new URLSearchParams({
    serviceId: idIn(services, "Flash pequeno"),
    artistId: idIn(artists),
    from: studioDay(FROM_DAY),
    days: String(DAYS_READ),
  });
  const { slots } = await read(page, `/api/public/studios/demo/booking/slots?${query.toString()}`);
  const wall = new Intl.DateTimeFormat("sv-SE", { dateStyle: "short", timeStyle: "short", timeZone: "Europe/Lisbon" });
  const byDay = new Map<string, string[]>();
  for (const slot of Array.isArray(slots) ? slots : []) {
    const [day = "", time = ""] = wall.format(new Date(String(slot))).split(" ");
    byDay.set(day, [...(byDay.get(day) ?? []), time]);
  }
  return byDay;
}

/** A day the studio works, "Pessoal" is busy, and 10:00 can be booked. */
function dayToBlock(free: ReadonlyMap<string, string[]>): string {
  const found = [...free].find(([day, times]) => {
    const weekday = new Date(`${day}T00:00:00Z`).getUTCDay();
    return weekday >= TUESDAY && weekday <= FRIDAY && times.includes("10:00");
  });
  if (found === undefined) {
    throw new Error("the demo studio has no free weekday morning");
  }
  return found[0];
}

/** How many busy times read from Google the agenda has on `day`. */
async function blocksFromGoogle(page: Page, day: string): Promise<number> {
  const { busy } = await read(page, `/api/agenda?from=${day}T00:00:00Z&to=${day}T23:00:00Z`);
  return (Array.isArray(busy) ? busy : []).filter((block) => isRecord(block) && block["source"] === "google").length;
}

/** Presses the button and comes back: the fake's sign-in page answers at once, as one that is allowed. */
async function connect(page: Page): Promise<void> {
  await page.goto(SETTINGS);
  await expect(card(page).getByText(say("calendar_lead_permission"))).toBeVisible();
  await check(page, "a calendar to connect");
  await cardButton(page, "calendar_connect").click();
  await expect(card(page).getByText(say("calendar_said_connected"))).toBeVisible();
  await expectFocusOnCard(page);
  await expect(page).toHaveURL(new RegExp(`${SETTINGS}$`, "u"));
  await expect(card(page).getByText(say("calendar_account", { account: ACCOUNT }))).toBeVisible();
  // The calendar for the sessions, and the first reading, come from jobs.
  await expect(card(page).getByText(say("calendar_making"))).toHaveCount(0, { timeout: JOB_MS });
  await expect(card(page).getByText(/^Última leitura: /u)).toBeVisible({ timeout: JOB_MS });
  await expect(card(page).getByRole("checkbox", { name: "Principal" })).toBeChecked();
}

async function choosePersonal(page: Page): Promise<void> {
  await card(page).getByRole("checkbox", { name: PERSONAL.name }).click();
  await cardButton(page, "agenda_artist_save").click();
  await expect(card(page).getByText(say("calendar_choice_saved"))).toBeVisible();
  await check(page, "a connected calendar");
}

/** The week says whose the busy time is, and that it is not time off. */
async function expectInWeek(page: Page, day: string): Promise<void> {
  await page.goto(`/app/agenda?week=${day}`);
  const busy = page
    .getByRole("main")
    .getByRole("listitem")
    .filter({ hasText: say("agenda_block_google") });
  await expect(busy.first()).toContainText(/10:00\s–\s12:00/u);
  await expect(page.getByRole("main").getByText(say("agenda_block"), { exact: true })).toHaveCount(0);
  await check(page, "a week with a busy time from Google");
}

/** The seed's own request, at 16:00: nothing is on it, so nothing but the confirmation is said. */
async function confirmRequest(page: Page): Promise<void> {
  await page.goto("/app/agenda");
  await page.getByRole("button", { name: say("request_confirm_named", { name: "Teresa Lobo" }) }).click();
  await expect(page.getByText(/^Pedido de Teresa Lobo confirmado: /u)).toBeVisible();
  await expect(page.getByText(say("session_warning_busy"))).toHaveCount(0);
  await expect(page.getByRole("main").getByRole("alert")).toHaveCount(0);
}

async function disconnect(page: Page): Promise<void> {
  await page.goto(SETTINGS);
  await cardButton(page, "calendar_disconnect").click();
  const dialog = page.getByRole("dialog", { name: say("calendar_disconnect_title") });
  await expect(dialog.getByText(say("calendar_disconnect_studios"))).toBeVisible();
  await check(page, "disconnecting");
  await dialog.getByRole("button", { name: say("calendar_disconnect"), exact: true }).click();
  await expect(card(page).getByText(say("calendar_said_disconnected"))).toBeVisible();
  await expectFocusOnCard(page);
  await expect(cardButton(page, "calendar_connect")).toBeVisible();
}

test("an artist connects a calendar, its busy times close the agenda, and disconnecting opens it again", async ({
  page,
}) => {
  // Four looks by axe, and two jobs.
  test.slow();
  await signIn(page, say);
  await page.waitForURL("**/app");
  const before = await freeTimes(page);
  const day = dayToBlock(before);

  await connect(page);
  await choosePersonal(page);
  await expect.poll(() => blocksFromGoogle(page, day), { timeout: JOB_MS }).toBe(1);
  const during = await freeTimes(page);
  expect(during.get(day)).toStrictEqual(before.get(day)?.filter((time) => time >= FREE_AGAIN));
  await expectInWeek(page, day);

  await confirmRequest(page);
  await disconnect(page);
  expect(await blocksFromGoogle(page, day)).toBe(0);
  const after = await freeTimes(page);
  expect(after.get(day)).toStrictEqual(before.get(day));
});

const CONNECTED = {
  status: "active",
  canWrite: true,
  canReadBusy: true,
  calendarReady: true,
  accountLabel: ACCOUNT,
  lastReadAt: "2027-01-04T10:05:00Z",
  unreadable: [],
};

/** What the card says of a connection that is not as it should be. */
const STATES = [
  { what: "an access that ended", connection: { ...CONNECTED, status: "needs_reauth" }, says: "calendar_broken" },
  {
    what: "permissions left out",
    connection: { ...CONNECTED, canWrite: false, canReadBusy: false, calendarReady: false },
    says: "calendar_no_write",
  },
  { what: "a calendar being made", connection: { ...CONNECTED, calendarReady: false }, says: "calendar_making" },
  {
    what: "a calendar that cannot be read",
    connection: { ...CONNECTED, unreadable: [PERSONAL.id] },
    says: "calendar_unreadable_hint",
  },
] as const;

function answer(body: unknown, status = 200): (route: Route) => Promise<void> {
  return (route) => route.fulfill({ status, json: body });
}

test("the card says in plain words what does not work", async ({ page }) => {
  test.slow();
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.route(CALENDARS, answer({ items: [PERSONAL] }));
  for (const { what, connection, says } of STATES) {
    // oxlint-disable no-await-in-loop -- one page, in one state after the other
    await page.unroute(CONNECTION);
    await page.route(CONNECTION, answer(connection));
    await page.goto(SETTINGS);
    await expect(card(page).getByText(say(says))).toBeVisible();
    await check(page, what);
    // oxlint-enable no-await-in-loop
  }
  // The last connection stands while its calendars do not come.
  await page.unroute(CALENDARS);
  await page.route(CALENDARS, answer({ code: "internal", message: "" }, SERVER_ERROR));
  await page.reload();
  await expect(card(page).getByText(say("calendar_list_failed"))).toBeVisible();
  await expect(cardButton(page, "calendar_disconnect")).toBeVisible();
  await check(page, "calendars that do not load");
});

test("an access that ended is said on the agenda, with the way to the card", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.route(CONNECTION, answer({ ...CONNECTED, status: "needs_reauth" }));
  await page.goto("/app/agenda");
  await expect(page.getByText(say("calendar_banner"))).toBeVisible();
  await check(page, "the agenda with a broken connection");
  await page.getByRole("link", { name: say("calendar_reconnect"), exact: true }).click();
  await expect(cardButton(page, "calendar_reconnect")).toBeVisible();
  await expectFocusOnCard(page);
  await expect(page.getByRole("heading", { name: say("calendar_title"), exact: true })).toBeInViewport();
});
