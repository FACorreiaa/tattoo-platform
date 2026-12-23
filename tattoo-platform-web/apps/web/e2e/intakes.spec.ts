import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { landscapeJpeg, signedInStudio } from "./fixtures/images.ts";
import type { Lead } from "./fixtures/intakes.ts";
import { newLeads, submitLead, unusedPhone } from "./fixtures/intakes.ts";
import { reseed } from "./global-setup.ts";
import { copy, navLinks, signIn, studioDay, switcher, switchStudio, typeDate } from "./support.ts";

// The studio's side of the intake (Phase 2b): the inbox, a request's card and the owner's rules, on a phone and on
// a desktop. Each journey sends one request, so the file spends two of the five an hour that are stored; intake.spec.ts spends two.
const say = copy("pt-PT");
const RUN = Date.now().toString(36);
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";
const DEVICES = {
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 },
  desktop: { viewport: { width: 1280, height: 800 }, isMobile: false, hasTouch: false, deviceScaleFactor: 1 },
} as const;
const CARD_PAGE = /\/app\/intakes\/[\da-f-]{36}$/u;
const CLIENT_PAGE = /\/app\/clients\/[\da-f-]{36}$/u;

test.describe.configure({ mode: "serial" });
test.beforeAll(reseed);
// Puts the studio's rules back, and empties the inbox, whether or not the tests passed.
test.afterAll(reseed);

/** The badge says it twice: the number to the eye, and "3 novos" to a screen reader. */
function navText(count: number): string {
  if (count === 0) {
    return say("nav_intakes");
  }
  const words = count === 1 ? say("inbox_new_one") : say("inbox_new_other", { count: String(count) });
  return `${say("nav_intakes")}${count} ${words}`;
}

/** The row of `lead` in the inbox: the whole row is one link. */
function row(page: Page, lead: Lead): ReturnType<Page["getByRole"]> {
  return page.getByRole("main").getByRole("link", { name: lead.name });
}

function filter(page: Page, key: string): ReturnType<Page["getByRole"]> {
  return page.getByRole("radiogroup", { name: say("inbox_filter_label") }).getByRole("radio", { name: say(key) });
}

async function noSideways(page: Page): Promise<void> {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide, "the page does not scroll sideways").toBe(0);
}

/** Opens the lead from the home, and checks what the visitor gave and the way to answer. */
async function openFromHome(page: Page, lead: Lead): Promise<void> {
  await page.goto("/app");
  const fresh = page.getByRole("region", { name: say("inbox_home_title") });
  await expect(fresh.getByRole("link", { name: lead.name })).toBeVisible();
  expect(await seriousViolations(page), "axe on the home with new requests").toStrictEqual([]);
  await fresh.getByRole("link", { name: say("inbox_home_all") }).click();
  await page.waitForURL("**/app/intakes");
  await expect(filter(page, "inbox_filter_new")).toBeChecked();
  await expect(row(page, lead)).toContainText(`${say("intake_zone_forearm")} · ~14 cm`);
  await noSideways(page);
  expect(await seriousViolations(page), "axe on the inbox").toStrictEqual([]);
  await row(page, lead).click();
  await page.waitForURL(CARD_PAGE);
}

async function checkCard(page: Page, lead: Lead): Promise<void> {
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(lead.name);
  await expect(page.getByText("Uma andorinha em voo.")).toBeVisible();
  // The card asks again by itself while the images' variants are being made.
  const reference = page.getByRole("link", { name: say("inbox_ref_name", { number: "1" }) });
  await expect(reference).toBeVisible({ timeout: 20_000 });
  const larger = await page.request.get((await reference.getAttribute("href")) ?? "");
  expect(larger.headers()["content-type"], "the reference opens as an image").toMatch(/^image\//u);
  const reply = page.getByRole("link", { name: say("inbox_reply_whatsapp") });
  await expect(reply).toHaveAttribute(
    "href",
    new RegExp(String.raw`^https://wa\.me/${lead.phone.slice(1)}\?text=`, "u"),
  );
  await expect(reply).toHaveAttribute("target", "_blank");
  await noSideways(page);
  expect(await seriousViolations(page), "axe on the card").toStrictEqual([]);
}

async function becomeClient(page: Page, lead: Lead): Promise<void> {
  await page.getByRole("button", { name: say("client_create") }).click();
  await page.waitForURL(CLIENT_PAGE);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(lead.name);
  await expect(page.getByText(say("inbox_client_matched"))).toHaveCount(0);
  await page.goBack();
  await expect(page.getByRole("link", { name: say("inbox_view_client") })).toBeVisible();
  await expect(page.getByRole("button", { name: say("client_create") })).toHaveCount(0);
  // A client's request is part of their record.
  await expect(page.getByRole("button", { name: say("inbox_delete") })).toHaveCount(0);
}

/**
 * Books a session from the card, and comes back to it. Late in the evening a month ahead: neither the seed nor
 * agenda.spec.ts has a session then, on whichever day the suite runs.
 */
async function bookSession(page: Page, lead: Lead): Promise<void> {
  await page.getByRole("link", { name: say("session_book") }).click();
  await page.waitForURL("**/app/agenda/new?lead=*");
  await expect(page.getByRole("region", { name: say("session_lead_title") })).toContainText(lead.name);
  await page.getByLabel(say("session_service_label")).selectOption({ label: "Flash pequeno" });
  await typeDate(page, say("session_day"), studioDay(30));
  await page.getByLabel(say("session_time")).fill("21:00");
  await noSideways(page);
  expect(await seriousViolations(page), "axe on a session for a request").toStrictEqual([]);
  await page.getByRole("button", { name: say("session_book") }).click();
  await expect(page.getByText(say("session_booked"))).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(lead.name);
  await page.getByRole("link", { name: say("session_lead_open") }).click();
  await page.waitForURL(CARD_PAGE);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(lead.name);
  await expect(page.getByRole("link", { name: /^Sessão: .*21:00$/u })).toBeVisible();
  // Booked by the session itself: the card no longer offers to.
  await expect(page.getByRole("link", { name: say("session_book") })).toHaveCount(0);
  expect(await seriousViolations(page), "axe on a booked request").toStrictEqual([]);
}

/** Erases the request whose card is open: it leaves the inbox it was opened from, and its image cannot be read. */
async function erase(page: Page, lead: Lead): Promise<void> {
  const card = page.url();
  const reference = page.getByRole("link", { name: say("inbox_ref_name", { number: "1" }) });
  const image = (await reference.getAttribute("href")) ?? "";
  await page.getByRole("button", { name: say("inbox_delete") }).click();
  const dialog = page.getByRole("dialog", { name: say("inbox_delete_title") });
  await expect(dialog).toContainText(lead.name);
  expect(await seriousViolations(page), "axe on the delete dialog").toStrictEqual([]);
  await dialog.getByRole("button", { name: say("inbox_delete_confirm") }).click();
  await page.waitForURL("**/app/intakes?status=replied");
  await expect(page.getByText(say("inbox_deleted"))).toBeFocused();
  await expect(filter(page, "inbox_filter_replied")).toBeChecked();
  await expect(page.locator("main [aria-busy]")).toHaveCount(0);
  await expect(row(page, lead)).toHaveCount(0);
  const gone = await page.request.get(image);
  expect(gone.status(), "the erased image").toBe(404);
  await page.goto(card);
  await expect(page.getByText(say("inbox_not_found"))).toBeVisible();
}

for (const [device, use] of Object.entries(DEVICES)) {
  test.describe(`on a ${device}`, () => {
    test.use(use);
    const isPhone = device === "phone";

    test(`a request is read, answered, and ${isPhone ? "becomes a client with a session" : "erased"}`, async ({
      page,
      request,
    }) => {
      await signIn(page, say);
      await page.waitForURL("**/app");
      const studio = await signedInStudio(page.request);
      const before = await newLeads(studio);
      const lead: Lead = {
        name: `Rita ${device} ${RUN}`,
        phone: await unusedPhone(studio),
        idea: `Uma andorinha em voo.\n${"comprida".repeat(30)}`,
        references: [await landscapeJpeg(page, 200, "R")],
      };
      await submitLead(request, lead);

      await page.reload();
      await expect.poll(() => navLinks(page, say)).toContain(navText(before + 1));
      await openFromHome(page, lead);
      await checkCard(page, lead);

      const moved = say("inbox_moved", { status: say("inbox_filter_replied") });
      await page.getByRole("button", { name: say("inbox_mark_replied") }).click();
      await expect(page.getByText(moved)).toBeFocused();
      await expect.poll(() => navLinks(page, say)).toContain(navText(before));
      await page.getByRole("link", { name: say("inbox_back") }).click();
      await page.waitForURL("**/app/intakes");
      await expect(filter(page, "inbox_filter_new")).toBeChecked();
      await expect(page.locator("main [aria-busy]")).toHaveCount(0);
      await expect(row(page, lead)).toHaveCount(0);

      // The filter is in the address: a card's way back, and the browser's, return to it.
      await filter(page, "inbox_filter_replied").click();
      await page.waitForURL("**/app/intakes?status=replied");
      await row(page, lead).click();
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(lead.name);
      await page.goBack();
      await expect(filter(page, "inbox_filter_replied")).toBeChecked();
      await row(page, lead).click();

      await (isPhone ? becomeClient(page, lead) : erase(page, lead));
      if (isPhone) {
        await bookSession(page, lead);
      }
    });
  });
}

test("the owner's rules are the form's at once", async ({ page, request }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.goto("/app/studio");
  await page.getByLabel(say("rules_minimum")).fill("75,50");
  await page.getByRole("checkbox", { name: say("intake_zone_ribs"), exact: true }).click();
  await noSideways(page);
  expect(await seriousViolations(page), "axe on the rules").toStrictEqual([]);
  await page.getByRole("button", { name: say("rules_save") }).click();
  await expect(page.getByText(say("rules_saved"))).toBeVisible();

  const answer = await request.get("/api/public/studios/demo/intake");
  const intake: unknown = await answer.json();
  // What the form did not change is still there: the save replaces every rule.
  expect(intake).toMatchObject({
    minSessionCents: 7550,
    acceptsCoverUps: true,
    budgetOptionsCents: [8000, 15_000, 30_000, 60_000],
    privacyText: expect.stringContaining("estúdio de demonstração"),
  });
  await page.addInitScript(() => {
    const draft = { source: "instagram", coverUp: "no", idea: "Uma andorinha em voo." };
    localStorage.setItem("tp-intake:demo", JSON.stringify({ savedAt: Date.now(), draft }));
  });
  await page.goto("/demo/intake#placement");
  await expect(page.getByRole("heading", { level: 1, name: say("intake_step_placement") })).toBeVisible();
  await page.getByRole("radio", { name: say("intake_view_front"), exact: true }).click();
  await page.getByLabel(say("intake_zone_label")).selectOption("ribs");
  await page.getByRole("radio", { name: say("intake_side_left"), exact: true }).click();
  await page.getByRole("button", { name: say("intake_next") }).click();
  const why = say("intake_declined_placement", { zone: say("intake_zone_ribs") });
  await expect(page.getByText(why)).toBeVisible();
});

test("a guest artist gets no requests and no rules", async ({ page }) => {
  await signIn(page, say, "guest@estudio.test");
  await page.waitForURL("**/app");
  // The session opens on either of the guest's two studios; they own the other one, which has requests and rules.
  await expect(switcher(page, say, DEMO_STUDIO).or(switcher(page, say, GUEST_STUDIO))).toBeVisible();
  if (await switcher(page, say, GUEST_STUDIO).isVisible()) {
    await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
  }

  const asked: string[] = [];
  page.on("request", (sent) => {
    if (/\/api\/intakes?(?:\/|\?|$)/u.test(sent.url())) {
      asked.push(sent.url());
    }
  });
  await page.goto("/app/studio");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("profile_owner_only_title"));
  await expect(page.getByRole("button", { name: say("rules_save") })).toHaveCount(0);
  await page.goto("/app/intakes");
  await expect(page.getByText(say("forbidden_for_guest"))).toBeVisible();
  const links = await navLinks(page, say);
  expect(links.join(" ")).not.toContain(say("nav_intakes"));
  expect(asked).toStrictEqual([]);
});
