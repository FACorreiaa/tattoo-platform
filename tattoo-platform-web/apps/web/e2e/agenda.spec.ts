import type { Locator, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { copy, signIn, studioDay, typeDate } from "./support.ts";

// The agenda (Phase 2c): a service and hours of the owner's, then one session from booked to paid, on a phone.
const say = copy("pt-PT");
const RUN = Date.now().toString(36);
const SERVICE = `Retoque ${RUN}`;
const CLIENT = `Vera Agenda ${RUN}`;
const SESSION_PAGE = /\/app\/agenda\/[\da-f-]{36}$/u;
const SUNDAY = "domingo";
const DAYS_IN_WEEK = 7;

/**
 * A Sunday two to three weeks ago. Past, because only a session that has started can be completed; well before the
 * seed's own sessions, a few days around today; and a day the seed's studio is closed, whatever day the suite runs.
 */
const DAY = studioDay(-2 * DAYS_IN_WEEK - new Date(`${studioDay(0)}T00:00:00Z`).getUTCDay());

test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 });
// Puts the studio's services, hours and sessions back, whether or not the test passed.
test.afterAll(reseed);

/** The page fits the phone, and axe finds nothing serious in either mode. */
async function check(page: Page, what: string): Promise<void> {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide, `${what} does not scroll sideways`).toBe(0);
  expect(await seriousViolations(page), `axe on ${what}`).toStrictEqual([]);
}

function button(page: Page, key: string): Locator {
  return page.getByRole("button", { name: say(key), exact: true });
}

function field(page: Page, key: string): Locator {
  return page.getByLabel(say(key), { exact: true });
}

/** The message a field marked invalid points at. */
async function expectError(input: Locator, key: string): Promise<void> {
  await expect(input).toHaveAttribute("aria-invalid", "true");
  await expect(input).toHaveAccessibleDescription(say(key));
}

async function addService(page: Page): Promise<void> {
  await page.goto("/app/services");
  await button(page, "services_add").click();
  await field(page, "services_name_label").fill(SERVICE);
  await field(page, "services_price_label").fill("90");
  await field(page, "services_duration_label").selectOption("90");
  await button(page, "services_save").click();
  await expect(page.getByText(say("services_saved", { name: SERVICE }))).toBeVisible();
}

/** Opens Sundays from 10:00 to 13:00. */
async function openSundays(page: Page): Promise<void> {
  await page.goto("/app/agenda/settings");
  await page
    .getByRole("button", { name: new RegExp(`^${say("agenda_range_add_named", { day: SUNDAY })}$`, "iu") })
    .click();
  const sunday = page.getByRole("group", { name: new RegExp(`^${SUNDAY}$`, "iu") });
  await sunday.getByLabel(say("agenda_range_start")).fill("10:00");
  await sunday.getByLabel(say("agenda_range_end")).fill("13:00");
  await button(page, "agenda_artist_save").first().click();
  await expect(page.getByText(say("agenda_artist_saved"))).toBeVisible();
}

/** Fills the service and the time, and tries to book. */
async function book(page: Page, time: string): Promise<void> {
  await field(page, "session_service_label").selectOption({ label: SERVICE });
  await expect(field(page, "services_price_label")).toHaveValue("90");
  await expect(field(page, "services_duration_label")).toHaveValue("90");
  await typeDate(page, say("session_day"), DAY);
  await field(page, "session_time").fill(time);
  await button(page, "session_book").click();
}

async function bookNewContact(page: Page): Promise<void> {
  await page.goto("/app/agenda");
  await page.getByRole("link", { name: say("session_new") }).click();
  await page.waitForURL("**/app/agenda/new");
  await button(page, "session_contact_new").click();
  await field(page, "client_name_label").fill(CLIENT);
  await field(page, "client_email_label").fill(`agenda-${RUN}@example.test`);
  await check(page, "a new session");
  await book(page, "10:00");
  await page.waitForURL(SESSION_PAGE);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(CLIENT);
  await expect(page.getByText(say("session_booked"))).toBeVisible();
  // Sundays were closed until this test opened them.
  await expect(page.getByText(say("session_warning_hours"))).toHaveCount(0);
}

/** The same hour for someone else: refused on the field, with everything typed still there. */
async function bookSameSlot(page: Page): Promise<void> {
  await page.goto("/app/agenda/new");
  await field(page, "session_client_label").fill("Beatriz");
  await page.getByRole("option", { name: /^Beatriz Santos/u }).click();
  await book(page, "11:00");
  await expectError(field(page, "session_time"), "session_slot_taken");
  await expect(field(page, "session_time")).toBeFocused();
  await expect(field(page, "session_time")).toHaveValue("11:00");
  await expect(field(page, "session_client_label")).toHaveValue("Beatriz Santos");
  await check(page, "a taken hour");
}

/** Opens the session from the week it is in. */
async function openFromWeek(page: Page): Promise<void> {
  await page.goto(`/app/agenda?week=${DAY}`);
  const row = page.getByRole("main").getByRole("link", { name: CLIENT });
  await expect(row).toHaveCount(1);
  await check(page, "the week");
  await row.click();
  await page.waitForURL(SESSION_PAGE);
}

async function move(page: Page): Promise<void> {
  await button(page, "session_move").click();
  await expect(field(page, "session_time")).toHaveValue("10:00");
  await field(page, "session_time").fill("12:00");
  await check(page, "moving a session");
  await button(page, "agenda_artist_save").click();
  await expect(page.getByText(say("session_moved"))).toBeVisible();
  // Until 13:30, past the hours of the day.
  await expect(page.getByText(say("session_warning_hours"))).toBeVisible();
  await expect(page.getByText(/12:00\s–\s13:30/u)).toBeVisible();
}

async function complete(page: Page): Promise<void> {
  await button(page, "agenda_status_completed").click();
  await expect(field(page, "session_paid_label")).toHaveValue("90");
  await field(page, "session_paid_label").fill("120");
  await check(page, "completing a session");
  await button(page, "agenda_artist_save").click();
  await expect(button(page, "session_fix_no_show")).toBeVisible();
  // The pressed button has gone, so what was done has the focus.
  await expect(page.locator(":focus")).toHaveText(/^Sessão feita\..*120\s€/u);
  await check(page, "a completed session");
}

test("a session is booked, moved and paid, and is on the client's page", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await addService(page);
  await openSundays(page);
  await bookNewContact(page);
  await bookSameSlot(page);
  await openFromWeek(page);
  await check(page, "a session's page");
  await move(page);
  await complete(page);

  await page.getByRole("main").getByRole("link", { name: CLIENT }).click();
  await page.waitForURL(/\/app\/clients\/[\da-f-]{36}$/u);
  const activity = page.getByRole("region", { name: say("activity_title") });
  const sessions = activity.getByRole("listitem").filter({ hasText: say("event_kind_session") });
  await expect(sessions).toHaveCount(1);
  await expect(sessions).toContainText(/120,00\s€/u);
});
