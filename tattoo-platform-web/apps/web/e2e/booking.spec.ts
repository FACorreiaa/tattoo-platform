import type { Browser, Locator, Page, TestInfo } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, DEMO_OWNER, latestEmail, signIn } from "./support.ts";

// Booking in public (Phase 2c), on a phone, against the seeded demo studio: it takes bookings with one artist,
// has three services, one of them by quote, and policies. The API counts by address, in its memory, and this whole
// suite is one address: 5 stored requests an hour and 60 reads of free times a minute. This spec stores two
// requests, each of its own contact (a contact may have 2 open and 4 a day), and is refused once.
const say = copy("pt-PT");
const RUN = Date.now().toString(36);
const SERVICE = "Flash pequeno";
const BY_QUOTE = "Sessão longa";
const FIRST = { name: `Primeira ${RUN}`, email: `booking-first-${RUN}@example.test` };
const LATE = { name: `Segunda ${RUN}`, email: `booking-late-${RUN}@example.test` };
const IDEA = `Um feto ${RUN}`;
const LINK = /\/demo\/booking\/(?<token>[\w-]{43})$/u;

test.afterAll(reseed);

function button(page: Page, key: string): Locator {
  return page.getByRole("button", { name: say(key), exact: true });
}

function chips(page: Page, key: string): Locator {
  return page.getByRole("radiogroup", { name: say(key) }).getByRole("radio");
}

function bookLink(page: Page, service: string): Locator {
  return page.getByRole("link", { name: say("offer_book_named", { service }), exact: true });
}

async function expectTitle(page: Page, key: string, values?: Readonly<Record<string, string>>): Promise<void> {
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say(key, values));
}

/** Nothing sticks out sideways, and no serious violation, in both modes. */
async function check(page: Page, what: string): Promise<void> {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide, `${what} does not scroll sideways`).toBe(0);
  expect(await seriousViolations(page), `axe on ${what}`).toStrictEqual([]);
}

/** Another visitor's phone. */
async function visitorOn(browser: Browser, testInfo: TestInfo): Promise<Page> {
  const context = await browser.newContext(contextOptions(testInfo.project.use));
  return context.newPage();
}

/**
 * The second day with a free hour. The notice the studio asks for ends inside the first one, which can leave it a
 * single hour, or none by the time it is asked for: too few for two visitors, late in the afternoon.
 */
function wholeDay(page: Page): Locator {
  return chips(page, "book_day_label").nth(1);
}

/** From the studio's page to the form, up to the first free hour of a whole day. */
async function fill(page: Page, { name, email }: typeof FIRST): Promise<void> {
  await page.goto("/demo");
  await bookLink(page, SERVICE).click();
  await expectTitle(page, "book_title", { service: SERVICE });
  await wholeDay(page).click();
  await chips(page, "book_time_label").first().click();
  await page.getByLabel(say("intake_name_label"), { exact: true }).fill(name);
  await page.getByLabel(say("book_email_label"), { exact: true }).fill(email);
}

/** The first hour was taken meanwhile: everything typed is still there, and another hour goes through. */
async function sendTakenThenNext(page: Page): Promise<void> {
  const times = page.getByRole("radiogroup", { name: say("book_time_label") });
  const taken = await chips(page, "book_time_label").first().textContent();
  await button(page, "book_submit").click();
  await expect(page.locator(":focus")).toHaveText(say("book_slot_taken"));
  await expect(times.getByRole("radio", { name: taken ?? "", exact: true })).toHaveCount(0);
  // The times were read again, and the focus is still on why nothing was sent.
  await expect(page.locator(":focus")).toHaveText(say("book_slot_taken"));
  await expect(page.getByLabel(say("book_email_label"), { exact: true })).toHaveValue(LATE.email);
  await check(page, "a taken hour");
  await chips(page, "book_time_label").first().click();
  await button(page, "book_submit").click();
  await expectTitle(page, "book_sent_title");
}

/** The private link the page shows, and its token. */
async function privateLink(page: Page): Promise<{ url: string; token: string }> {
  await expectTitle(page, "book_sent_title");
  const url = await page.getByLabel(say("book_sent_link"), { exact: true }).inputValue();
  const token = LINK.exec(url)?.groups?.["token"];
  if (token === undefined) {
    throw new Error("the page shows no private link");
  }
  return { url, token };
}

/** Everything the browser keeps for the site. */
async function kept(page: Page): Promise<string> {
  const storage = await page.evaluate(() => JSON.stringify([localStorage, sessionStorage, history.state]));
  return storage + JSON.stringify(await page.context().cookies());
}

/** Waits for the studio's mail about the cancellation: the last of this test's, so none is left to hide a sign-in link. */
async function studioIsTold(page: Page): Promise<void> {
  const latest = async (): Promise<string | undefined> => {
    const mail = await latestEmail(page.request, DEMO_OWNER);
    return mail?.text;
  };
  await expect.poll(latest, { message: "the studio's mail" }).toContain("Primeira cancelou a marcação.");
}

/** The first free time in an answer of the API. */
function firstSlot(body: string): Date {
  const start = /\d{4}-\d\d-\d\dT[\d:.]+Z/u.exec(body)?.[0];
  if (start === undefined) {
    throw new Error("the demo studio has no free time");
  }
  return new Date(start);
}

/** Confirms the first visitor's request; the address of the session it became. */
async function confirmInTheConsole(page: Page): Promise<string> {
  await page.goto("/app/agenda");
  const session = await page.getByRole("link", { name: FIRST.name }).first().getAttribute("href");
  await page.getByRole("button", { name: say("request_confirm_named", { name: FIRST.name }) }).click();
  await expect(page.getByText(say("request_client_created"))).toBeVisible();
  return session ?? "";
}

/** Opens the link while the code that cancels cannot be fetched: how the session stands is there, and a reload brings it. */
async function openWithoutCancel(page: Page, url: string): Promise<void> {
  const code = /CancelBooking/u;
  await page.route(code, (route) => route.abort());
  await page.goto(url);
  await expectTitle(page, "manage_confirmed_title");
  await expect(page.getByText(say("manage_cancel_missing"))).toBeVisible();
  await check(page, "a session without the way to cancel");
  await page.unroute(code);
  await page.getByRole("link", { name: say("common_reload") }).click();
  await expect(button(page, "manage_cancel_session")).toBeVisible();
  await expect(page).toHaveURL(url);
}

/** Fills in the form before the session: the age first, then what they want, and the policies as they stand. */
async function sendForm(page: Page): Promise<void> {
  await button(page, "form_open").click();
  await expect(page.locator(":focus")).toHaveText(say("form_title"));
  await chips(page, "form_adult_label").getByText(say("form_yes"), { exact: true }).click();
  await page.getByLabel(say("form_idea_label"), { exact: true }).fill(IDEA);
  await page.getByLabel(say("form_width_label"), { exact: true }).fill("6,5");
  await check(page, "the form before a session");
  await button(page, "form_submit").click();
  // Nothing goes before the policies are accepted.
  await expect(page.locator(":focus")).toHaveRole("checkbox");
  await check(page, "a form without a yes to the policies");
  await page.getByRole("checkbox", { name: say("form_policies_accept") }).click();
  await button(page, "form_submit").click();
  await expect(page.getByText(say("form_sent"))).toBeVisible();
  await check(page, "a session with its form sent");
}

/** The studio reads the form on the session's page. */
async function readForm(page: Page, session: string): Promise<void> {
  await page.goto(session);
  const form = page.getByRole("region", { name: say("session_form_title") });
  await expect(form.getByText(IDEA)).toBeVisible();
  await check(page, "a session's page with its form");
}

/** Calls the session off through its link; the page then says so, and the focus is on it. */
async function cancel(page: Page): Promise<void> {
  await button(page, "manage_cancel_session").click();
  await check(page, "cancelling a session");
  await button(page, "manage_cancel_confirm").click();
  await expectTitle(page, "manage_cancelled_title");
  await expect(page.locator(":focus")).toHaveText(say("manage_cancelled_title"));
  await expect(button(page, "manage_cancel_session")).toHaveCount(0);
}

test("a visitor asks for an hour, the studio confirms it, and the visitor's link shows it and calls it off", async ({
  browser,
  page,
}, testInfo) => {
  // Two visitors, the owner and ten looks by axe.
  test.slow();
  // Before any request: the studio's mails about them go where its sign-in link does, and only the latest is kept.
  await signIn(page, say);
  await page.waitForURL("**/app");
  const visitor = await visitorOn(browser, testInfo);
  const late = await visitorOn(browser, testInfo);
  const holding: string[] = [];
  const asked: string[] = [];
  visitor.on("request", (request) => {
    asked.push(request.url());
    holding.push(`${request.url()} ${request.postData() ?? ""}`);
  });

  // Two visitors look at the same free hour.
  await fill(visitor, FIRST);
  await fill(late, LATE);
  const day = await wholeDay(visitor).textContent();
  const hour = await chips(visitor, "book_time_label").first().textContent();
  await check(visitor, "the form");
  await button(visitor, "book_submit").click();
  const { url, token } = await privateLink(visitor);
  await expect(visitor.getByText(say("book_sent_email", { email: FIRST.email }))).toBeVisible();
  expect(await kept(visitor)).not.toContain(token);
  await check(visitor, "a sent request");
  await sendTakenThenNext(late);

  const session = await confirmInTheConsole(page);

  asked.length = 0;
  await openWithoutCancel(visitor, url);
  await check(visitor, "a confirmed session");
  await sendForm(visitor);
  await readForm(page, session);
  await cancel(visitor);
  // The link's page counts no visit, and its token goes to its own operations alone.
  expect(asked.filter((address) => address.includes("/signals"))).toStrictEqual([]);
  const own = `/api/public/studios/demo/bookings/${token}`;
  const sent = holding.filter((request) => request.includes(token) && !LINK.test(request.trim()));
  expect(sent.length).toBeGreaterThan(0);
  expect(sent.filter((request) => !request.includes(own))).toStrictEqual([]);
  expect(await kept(visitor)).not.toContain(token);

  // The hour is free again, for anyone.
  await late.goto("/demo");
  await bookLink(late, SERVICE).click();
  await chips(late, "book_day_label")
    .getByText(day ?? "", { exact: true })
    .click();
  await expect(late.getByRole("radio", { name: hour ?? "", exact: true })).toBeVisible();
  await studioIsTold(page);
  await Promise.all([visitor.context().close(), late.context().close()]);
});

test.describe("on a device in New York", () => {
  test.use({ timezoneId: "America/New_York" });

  test("the times are the studio's, and the page says so", async ({ page }) => {
    const slots = page.waitForResponse((response) => response.url().includes("/booking/slots?"));
    await page.goto("/demo");
    await bookLink(page, SERVICE).click();
    const start = firstSlot(await slots.then((response) => response.text()));
    const zone = say("book_zone_lisbon");
    await expect(page.getByText(say("book_zone_note", { zone }))).toBeVisible();
    await chips(page, "book_day_label").first().click();
    const inLisbon = new Intl.DateTimeFormat("pt-PT", { timeStyle: "short", timeZone: "Europe/Lisbon" }).format(start);
    await expect(chips(page, "book_time_label").first()).toHaveText(inLisbon);
  });
});

test("a link that opens nothing says so in the same words, whatever was wrong with it", async ({ page }) => {
  await page.goto(`/demo/booking/${"a".repeat(43)}`);
  await expectTitle(page, "manage_missing_title");
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", "noindex");
  await expect(page.locator('meta[name="referrer"]')).toHaveAttribute("content", "same-origin");
  await check(page, "a link that opens nothing");
});

test("with booking closed, nothing can be booked and the policies stay", async ({ browser, page }, testInfo) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.goto("/app/agenda/settings");
  await page.getByLabel(say("agenda_booking_open_label")).click();
  await button(page, "agenda_booking_save").click();
  await expect(page.getByText(say("agenda_booking_saved"))).toBeVisible();

  const visitor = await visitorOn(browser, testInfo);
  await visitor.goto("/demo");
  await expect(visitor.getByRole("link", { name: say("offer_ask_named", { service: SERVICE }) })).toBeVisible();
  await expect(visitor.getByRole("link", { name: say("offer_ask_named", { service: BY_QUOTE }) })).toBeVisible();
  await expect(bookLink(visitor, SERVICE)).toHaveCount(0);
  await button(visitor, "offer_policies").click();
  await expect(visitor.getByText(say("offer_min_age", { age: "18" }))).toBeVisible();
  await check(visitor, "the services of a studio closed to bookings");

  await visitor.goto("/demo/book?service=any");
  await expectTitle(visitor, "book_closed_title", { studio: "Estúdio Tinta Demo" });
  await expect(visitor.getByRole("link", { name: say("intake_ask") })).toBeVisible();
  await visitor.context().close();
});
