import type { Locator, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { copy, signIn } from "./support.ts";

// The reminders to send by hand (Phase 2c), on a phone: the seed's one, from the agenda to WhatsApp to sent.
const say = copy("pt-PT");
/** The demo studio's client with a phone and no email, whose session is tomorrow whatever day the suite runs. */
const CLIENT = "Vasco Antunes";
const PHONE = "447700900125";
const SERVICE = "Flash pequeno";
const ONE_TO_SEND = say("reminders_count_one", { count: "1" });
const PRIVATE_LINK = /http:\/\/localhost:\d+(?<path>\/demo\/booking\/[\w-]+)/u;

test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 });
// The one reminder is there again, and nothing another spec left to send: whatever ran before, and whatever fails here.
test.beforeAll(reseed);
test.afterAll(reseed);

/** The page fits the phone, and axe finds nothing serious in either mode. */
async function check(page: Page, what: string): Promise<void> {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide, `${what} does not scroll sideways`).toBe(0);
  expect(await seriousViolations(page), `axe on ${what}`).toStrictEqual([]);
}

/** On the smallest phone, at twice the text size, nothing sticks out sideways. */
async function checkLarge(page: Page, what: string): Promise<void> {
  const phone = page.viewportSize() ?? { width: 390, height: 844 };
  await page.setViewportSize({ width: 320, height: 800 });
  const large = await page.addStyleTag({ content: "html { font-size: 200% }" });
  const wide = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(wide, `${what} at twice the text size`).toBeLessThanOrEqual(320);
  await large.evaluate((style) => {
    if (style instanceof HTMLStyleElement) {
      style.remove();
    }
  });
  await page.setViewportSize(phone);
}

function button(page: Page, key: string): Locator {
  return page.getByRole("button", { name: say(key), exact: true });
}

/** The private link's path in the message that `whatsapp` opens with, which goes to the client's own number. */
async function linkIn(whatsapp: Locator): Promise<string> {
  const url = new URL((await whatsapp.getAttribute("href")) ?? "");
  expect(`${url.origin}${url.pathname}`).toBe(`https://wa.me/${PHONE}`);
  const path = PRIVATE_LINK.exec(url.searchParams.get("text") ?? "")?.groups?.["path"];
  expect(path, "the message has a private link").toBeDefined();
  return path ?? "";
}

test("staff send a reminder by WhatsApp, and the queue is up to date", async ({ page, context }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.goto("/app/agenda");
  await expect(page.getByRole("heading", { name: ONE_TO_SEND, exact: true })).toBeVisible();
  await check(page, "the agenda with a reminder to send");

  await button(page, "reminders_send").click();
  const card = page.getByRole("article", { name: CLIENT });
  await expect(card).toBeVisible();
  await expect(page).toHaveURL(/\/app\/agenda\?reminders=open$/u);
  await page.reload();
  await expect(card.getByText(say("reminder_h24"), { exact: true })).toBeVisible();
  await expect(card.getByText(SERVICE)).toContainText("17:00");
  await check(page, "a reminder");
  await checkLarge(page, "a reminder");

  await button(page, "session_message_prepare").click();
  const path = await linkIn(card.getByRole("link"));
  await check(page, "a reminder's message");
  await checkLarge(page, "a reminder's message");
  const theirs = await context.newPage();
  await theirs.goto(path);
  await expect(theirs.getByText(SERVICE, { exact: true })).toBeVisible();
  await theirs.close();

  await button(page, "reminder_sent").click();
  await expect(page.getByRole("heading", { name: say("reminders_done") })).toBeFocused();
  await expect(page.getByText(ONE_TO_SEND, { exact: true })).toHaveCount(0);
  await check(page, "the end of the queue");
  await button(page, "common_close").click();
  await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
  await expect(button(page, "reminders_send")).toHaveCount(0);
});
