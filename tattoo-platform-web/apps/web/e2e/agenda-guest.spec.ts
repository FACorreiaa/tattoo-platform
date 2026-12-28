import type { Browser, Locator, Page, TestInfo } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, signIn, studioDay, switcher, switchStudio } from "./support.ts";

// A guest artist in the agenda (Phase 2c), on a phone: the owner opens their hours, a visitor asks them for a time
// from the studio's page, and the guest confirms it and sees when the owner is busy. It stores one booking request,
// of the five an hour the suite has, and no lead.
const say = copy("pt-PT");
const RUN = Date.now().toString(36);
const VISITOR = { name: `Visita ${RUN}`, email: `guest-booking-${RUN}@example.test` };
const GUEST = "guest@estudio.test";
/** The name in the seed's invitation. */
const NAME = "@tp.demo.guest";
const SERVICE = "Flash pequeno";
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";
/** The weekday two days from now: past the notice the studio asks for, and within the seed's stay of the guest, which ends in four. */
const DAY = new Intl.DateTimeFormat("pt-PT", { weekday: "long", timeZone: "UTC" }).format(new Date(studioDay(2)));

test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 });
// Takes the guest's hours away again: the booking journeys count on one artist to book.
test.afterAll(reseed);

function button(page: Page, key: string): Locator {
  return page.getByRole("button", { name: say(key), exact: true });
}

function chips(page: Page, key: string): Locator {
  return page.getByRole("radiogroup", { name: say(key) }).getByRole("radio");
}

/** The page fits the phone, and axe finds nothing serious in either mode. */
async function check(page: Page, what: string): Promise<void> {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide, `${what} does not scroll sideways`).toBe(0);
  expect(await seriousViolations(page), `axe on ${what}`).toStrictEqual([]);
}

/** The same, and on the smallest phone at twice the text size the page's own content does not stick out sideways. */
async function checkLarge(page: Page, what: string): Promise<void> {
  await check(page, what);
  await page.setViewportSize({ width: 320, height: 800 });
  const large = await page.addStyleTag({ content: "html { font-size: 200% }" });
  const content = page.getByRole("main");
  const over = await content.evaluate((main) => main.scrollWidth - main.clientWidth);
  expect(over, `${what} does not scroll sideways with large text`).toBe(0);
  await large.evaluate((style) => {
    if (style instanceof HTMLStyleElement) {
      style.remove();
    }
  });
  await page.setViewportSize({ width: 390, height: 844 });
}

/** Someone else's phone. */
async function phoneOf(browser: Browser, testInfo: TestInfo): Promise<Page> {
  const context = await browser.newContext(contextOptions(testInfo.project.use));
  return context.newPage();
}

/** The guest's line on the studio's page. */
function guestLine(page: Page): Locator {
  return page
    .getByRole("list", { name: say("studio_guest_spots_label") })
    .getByRole("listitem")
    .first();
}

/** From the guest spots to the guest's hours: one day of the week, and bookable online. */
async function openHours(page: Page): Promise<void> {
  await page.goto("/app/guests");
  await expect(page.getByRole("link", { name: say("guest_hours_named", { name: NAME }) }).first()).toBeVisible();
  await check(page, "the guest spots");
  await page
    .getByRole("link", { name: say("guest_hours_named", { name: NAME }) })
    .first()
    .click();
  const panel = page.getByRole("region", { name: NAME });
  await expect(panel.getByLabel(say("agenda_name_label"))).toHaveValue(NAME);
  await panel.getByRole("checkbox").first().click();
  const add = say("agenda_range_add_named", { day: DAY });
  await panel.getByRole("button", { name: new RegExp(`^${add}$`, "iu") }).click();
  await panel.getByRole("button", { name: say("agenda_artist_save"), exact: true }).click();
  await expect(panel.getByText(say("agenda_artist_saved"))).toBeVisible();
  await check(page, "the guest's hours");
}

/** Asks the guest for the first hour of the one day they work. */
async function askGuest(page: Page): Promise<void> {
  await page.goto("/demo");
  await guestLine(page)
    .getByRole("link", { name: say("studio_guest_book_named", { artist: NAME }), exact: true })
    .click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("book_with", { artist: NAME }));
  await checkLarge(page, "what to ask a guest for");
  await page.getByRole("link", { name: SERVICE }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("book_title", { service: SERVICE }));
  await expect(page.getByRole("radio", { name: NAME })).toBeChecked();
  await expect(chips(page, "book_day_label")).toHaveCount(1);
  await chips(page, "book_day_label").click();
  await chips(page, "book_time_label").first().click();
  await page.getByLabel(say("intake_name_label"), { exact: true }).fill(VISITOR.name);
  await page.getByLabel(say("book_email_label"), { exact: true }).fill(VISITOR.email);
  await check(page, "the form for a guest");
  await button(page, "book_submit").click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("book_sent_title"));
}

/** Signs the guest in, on whichever of their two studios it opens, and goes to the demo's. */
async function signInGuest(page: Page): Promise<void> {
  await signIn(page, say, GUEST);
  await page.waitForURL("**/app");
  await expect(switcher(page, say, DEMO_STUDIO).or(switcher(page, say, GUEST_STUDIO))).toBeVisible();
  if (await switcher(page, say, GUEST_STUDIO).isVisible()) {
    await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
  }
}

test("a visitor books a guest artist, who confirms it and sees when the owner is busy", async ({
  browser,
  page,
}, testInfo) => {
  test.slow();
  await signIn(page, say);
  await page.waitForURL("**/app");
  const guest = await phoneOf(browser, testInfo);
  await signInGuest(guest);
  const visitor = await phoneOf(browser, testInfo);

  // With no hours yet, the guest is only asked for a quote.
  await visitor.goto("/demo");
  await guestLine(visitor)
    .getByRole("link", { name: say("studio_guest_ask_named", { artist: NAME }), exact: true })
    .click();
  await expect(visitor.getByText(`${DEMO_STUDIO} · ${NAME}`)).toBeVisible();
  await check(visitor, "the intake for a guest");

  await openHours(page);
  await askGuest(visitor);

  await guest.goto("/app/agenda");
  const confirm = guest.getByRole("button", { name: say("request_confirm_named", { name: VISITOR.name }) });
  await expect(confirm).toBeVisible();
  await expect(guest.getByRole("link", { name: say("session_new") })).toHaveCount(0);
  await checkLarge(guest, "a guest's request");
  await confirm.click();
  await expect(guest.locator(":focus")).toContainText(VISITOR.name);
  // The seed's session of tomorrow is the owner's.
  await guest.goto(`/app/agenda?week=${studioDay(1)}`);
  await expect(guest.getByText(say("agenda_occupied"), { exact: true }).first()).toBeVisible();
  await expect(guest.getByText("Vasco Antunes")).toHaveCount(0);
  await checkLarge(guest, "a guest's week");

  await guest.goto("/app/clients");
  await guest.getByRole("link", { name: VISITOR.name }).click();
  await expect(guest.getByRole("heading", { level: 1 })).toHaveText(VISITOR.name);

  // The owner has it in the week it is in, confirmed, with nothing left to answer.
  await page.goto(`/app/agenda?week=${studioDay(2)}`);
  await expect(page.getByRole("main").getByRole("link", { name: VISITOR.name })).toBeVisible();
  await expect(page.getByRole("button", { name: say("request_confirm_named", { name: VISITOR.name }) })).toHaveCount(0);
  await Promise.all([guest.context().close(), visitor.context().close()]);
});
