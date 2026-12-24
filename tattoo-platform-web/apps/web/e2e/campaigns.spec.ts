import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Draft } from "./campaignSteps.ts";
import { CAMPAIGN_PAGE, composeDraft, eligible, runTag, send, termValue } from "./campaignSteps.ts";
import { reseed } from "./global-setup.ts";
import {
  campaignCounts,
  clientIdByName,
  contextOptions,
  copy,
  emailWithSubject,
  latestEmail,
  navLinks,
  signIn,
  switcher,
  switchStudio,
} from "./support.ts";

// The Phase 1 exit journeys. They lean on the seed's VIP picture (cmd/seed): the default tiers,
// Black 1 (Marta Costa), Gold 2 (Inês Rodrigues, João Pereira), Silver 3 (Diogo Martins with email
// consent, Sofia Almeida without), Bronze 4, email consent for every client but Sofia, and WhatsApp
// consent for four tiered clients. The reseed before each test puts that state back: it deletes the
// campaigns an earlier test made, grants again the consent journey 3 withdraws, and clears the sign-in
// links. Each journey signs each user in once and keeps that page.
const say = copy("pt-PT");
const GUEST = "guest@estudio.test";
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";
const GOLD = { name: "Inês Rodrigues", email: "ines.rodrigues@example.test" };
const BLACK_EMAIL = "marta.costa@example.test";
const SILVER_EMAIL = "diogo.martins@example.test";
const TIERS = ["Bronze", "Silver", "Gold", "Black"] as const;
const WA_ME = "https://wa.me/447700900";
const UNSUBSCRIBE_PATH = /\/u\/[\w-]+/u;
/** A client's personal link, as `{page}` renders it. */
const PERSONAL_LINK = /\/c\/[\w-]+/u;
/** A seeded client's number, as the queue card prints it. */
const PHONE = /^\+447700900\d+$/u;

test.beforeEach(reseed);
// The specs after this one start from the seed too, with the hour's sign-in links back.
test.afterAll(reseed);

/** A Gold and Black email promo whose subject and text carry `{tier}` and `{discount}`. */
function tieredPromo(tag: string): Draft & { subject: string } {
  return {
    channel: "email",
    name: `Promo Gold e Black ${tag}`,
    tiers: ["Gold", "Black"],
    untiered: false,
    subject: `{tier}: {discount} de desconto (${tag})`,
    body: "Olá {name},\n\nComo cliente {tier}, tens {discount} de desconto na próxima sessão.\n\nAté breve!",
  };
}

/** The client page's email consent row. */
function emailConsentOf(page: Page): ReturnType<Page["getByRole"]> {
  return page
    .getByRole("region", { name: say("consent_title") })
    .getByRole("listitem")
    .filter({ has: page.getByRole("heading", { level: 3, name: say("consent_channel_email"), exact: true }) });
}

test.describe("Phase 1 exit journeys", () => {
  // Dialogs open instantly under reduced motion, so axe never measures one mid-entrance.
  test.use({ reducedMotion: "reduce" });

  test("1. the owner sends a Gold and Black promo by email, and only those clients get it", async ({ page }) => {
    await signIn(page, say);
    await page.waitForURL("**/app");
    const tag = runTag();
    const promo = tieredPromo(tag);
    await composeDraft(page, promo);
    expect(await eligible(page), "Gold and Black clients with email consent").toBe(3);
    expect(await seriousViolations(page), "axe on the draft and its preview").toStrictEqual([]);
    await send(page, promo.name, 3);
    expect(await seriousViolations(page), "axe on the sent campaign").toStrictEqual([]);

    const gold = await emailWithSubject(page.request, GOLD.email, `Gold: 10% de desconto (${tag})`);
    expect(gold.text).toContain("Gold");
    expect(gold.text).toContain("10%");
    expect(gold.headers["List-Unsubscribe"]).toMatch(/^<https?:\/\/\S+\/api\/public\/unsubscribe\/[\w-]+>$/u);
    await emailWithSubject(page.request, BLACK_EMAIL, `Black: 15% de desconto (${tag})`);
    // Each message is its own send job, so two mails in say nothing of the rest. Wait until the campaign
    // has settled: exactly three messages, all sent and none queued. Only then is a Silver mail ruled out.
    const campaignId = CAMPAIGN_PAGE.exec(page.url())?.groups?.["id"] ?? "";
    await expect
      .poll(() => campaignCounts(page.request, campaignId), { timeout: 10_000, intervals: [250, 500, 1000] })
      .toStrictEqual({ queued: 0, sent: 3, skipped: 0, failed: 0 });
    const silver = await latestEmail(page.request, SILVER_EMAIL);
    expect(silver?.subject ?? "", "the Silver client's latest mail").not.toContain(tag);
  });

  test("2. the owner sends a WhatsApp promo to everyone and works the queue through", async ({ page }) => {
    await signIn(page, say);
    await page.waitForURL("**/app");
    const tag = runTag();
    const name = `Promo WhatsApp ${tag}`;
    await composeDraft(page, {
      channel: "whatsapp",
      name,
      tiers: TIERS,
      untiered: true,
      body: `Olá {name}! Temos novidades no {studio}. (${tag})`,
    });
    const reach = await eligible(page);
    expect(reach, "clients with WhatsApp consent").toBeGreaterThan(0);
    await send(page, name, reach);

    const queued = await termValue(page, say("campaign_counts_queued"));
    expect(queued, "every message waits in the queue").toBe(reach);
    await page.getByRole("link", { name: say("campaign_open_queue") }).click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("queue_title"));
    for (let index = 1; index <= queued; index += 1) {
      const progress = say("queue_progress", { index: String(index), total: String(queued) });
      // oxlint-disable-next-line eslint/no-await-in-loop -- the queue shows one card at a time
      await expect(page.getByText(progress)).toBeVisible();
      const card = page.getByRole("article");
      // oxlint-disable-next-line eslint/no-await-in-loop -- as above
      const href = (await card.getByRole("link", { name: say("queue_open_whatsapp") }).getAttribute("href")) ?? "";
      expect(href.startsWith(WA_ME), `card ${index}'s link ${href} starts ${WA_ME}`).toBe(true);
      if (index === 1) {
        // oxlint-disable-next-line eslint/no-await-in-loop -- once, on the first card
        expect(await seriousViolations(page), "axe on the queue").toStrictEqual([]);
      }
      // The link opens WhatsApp in a new tab; the test never follows it, it only marks the card.
      // oxlint-disable-next-line eslint/no-await-in-loop -- as above
      await card.getByRole("button", { name: say("queue_mark_sent") }).click();
    }
    await expect(page.getByRole("heading", { level: 2, name: say("queue_done") })).toBeVisible();
    expect(await seriousViolations(page), "axe on the finished queue").toStrictEqual([]);

    await page.getByRole("link", { name: say("queue_back") }).click();
    await expect(page.getByRole("heading", { level: 2, name: say("campaign_counts_title") })).toBeVisible();
    await expect.poll(() => termValue(page, say("campaign_counts_sent"))).toBe(queued);
    // A count of zero is left out, so an emptied queue has no "Na fila" at all.
    await expect(page.getByRole("term").filter({ hasText: say("campaign_counts_queued") })).toHaveCount(0);
    expect(await seriousViolations(page), "axe on the worked campaign").toStrictEqual([]);
  });

  // On the phone the product is designed for first: the default project (playwright.config.ts).
  test("3. a client unsubscribes from a campaign email, and the next preview leaves them out", async ({
    page,
    browser,
    baseURL,
    viewport,
    isMobile,
    hasTouch,
    deviceScaleFactor,
    locale,
  }) => {
    await signIn(page, say);
    await page.waitForURL("**/app");
    const tag = runTag();
    const promo = tieredPromo(tag);
    await composeDraft(page, promo);
    const noConsentBefore = await termValue(page, say("campaign_preview_no_consent"));
    await send(page, promo.name, await eligible(page));
    const mail = await emailWithSubject(page.request, GOLD.email, `Gold: 10% de desconto (${tag})`);
    const link = UNSUBSCRIBE_PATH.exec(mail.text)?.[0];
    expect(link, "the unsubscribe link in the email text").toBeDefined();

    // The client opens the link on their own phone, with no session.
    const visitor = await browser.newContext(
      contextOptions({ baseURL, viewport, isMobile, hasTouch, deviceScaleFactor, locale, reducedMotion: "reduce" }),
    );
    try {
      const client = await visitor.newPage();
      const question = client.getByRole("heading", {
        level: 1,
        name: say("unsubscribe_question_email", { studio: DEMO_STUDIO }),
      });
      await client.goto(link ?? "");
      await expect(question).toBeVisible();
      expect(await seriousViolations(client), "axe on the unsubscribe question").toStrictEqual([]);
      await client.reload();
      await expect(question).toBeVisible();

      // Opening and reloading only read: the console still shows the consent granted.
      await page.goto(`/app/clients/${await clientIdByName(page.request, GOLD.name)}`);
      await expect(emailConsentOf(page)).toContainText(say("consent_status_granted"));
      expect(await seriousViolations(page), "axe on the client's consent").toStrictEqual([]);

      await client.getByRole("button", { name: say("unsubscribe_confirm") }).click();
      await expect(
        client.getByRole("heading", { level: 1, name: say("unsubscribe_done_email", { studio: DEMO_STUDIO }) }),
      ).toBeVisible();
      expect(await seriousViolations(client), "axe on the unsubscribe confirmation").toStrictEqual([]);
    } finally {
      await visitor.close();
    }

    await page.reload();
    await expect(emailConsentOf(page)).toContainText(say("consent_status_withdrawn"));
    await composeDraft(page, tieredPromo(runTag()));
    expect(await termValue(page, say("campaign_preview_no_consent")), "excluded for no consent").toBe(
      noConsentBefore + 1,
    );
  });

  test("5. a WhatsApp message that uses {page} opens with a fresh personal link", async ({ page, context }) => {
    // Nothing leaves the machine: WhatsApp's own page is answered here.
    await context.route("https://wa.me/**", (route) =>
      route.fulfill({ status: 200, contentType: "text/html", body: "<title>WhatsApp</title>" }),
    );
    await signIn(page, say);
    await page.waitForURL("**/app");
    const tag = runTag();
    const name = `Promo com link ${tag}`;
    await composeDraft(page, {
      channel: "whatsapp",
      name,
      tiers: TIERS,
      untiered: true,
      body: `Olá {name}! Vê o que há de novo: {page} (${tag})`,
    });
    const reach = await eligible(page);
    expect(reach, "clients with WhatsApp consent").toBeGreaterThan(0);
    await send(page, name, reach);
    await page.getByRole("link", { name: say("campaign_open_queue") }).click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("queue_title"));

    // The message has no stored link: the card offers a button, not a link to nowhere, and the number.
    const card = page.getByRole("article");
    const open = card.getByRole("button", { name: say("queue_open_whatsapp") });
    await expect(open).toBeVisible();
    await expect(card.getByRole("link", { name: say("queue_open_whatsapp") })).toHaveCount(0);
    await expect(card.getByText(PHONE)).toBeVisible();
    expect(await seriousViolations(page), "axe on a {page} card").toStrictEqual([]);

    // The press opens a tab and sends it to wa.me, with the personal link in place of `{page}`.
    const [tab] = await Promise.all([page.waitForEvent("popup"), open.click()]);
    await tab.waitForURL((url) => url.href.startsWith(WA_ME));
    const text = new URL(tab.url()).searchParams.get("text") ?? "";
    expect(text).toMatch(PERSONAL_LINK);
    expect(text).not.toContain("{page}");
    expect(text).toContain(tag);
    await tab.close();

    // The card is still there to mark: the queue moves on only then.
    await card.getByRole("button", { name: say("queue_mark_sent") }).click();
    const next = page.getByText(say("queue_progress", { index: "2", total: `${reach}` }));
    const done = page.getByRole("heading", { level: 2, name: say("queue_done") });
    await expect(next.or(done)).toBeVisible();
  });

  test("4. the guest sees neither VIP nor campaigns", async ({ page }) => {
    await signIn(page, say, GUEST);
    await page.waitForURL("**/app");
    // The session opens on the guest's earliest membership; both were seeded together, so either may come first.
    await expect(switcher(page, say, DEMO_STUDIO).or(switcher(page, say, GUEST_STUDIO))).toBeVisible();
    if (await switcher(page, say, GUEST_STUDIO).isVisible()) {
      await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
    }
    const links = await navLinks(page, say);
    expect(links).not.toContain(say("nav_vip"));
    expect(links).not.toContain(say("nav_campaigns"));
    expect(await seriousViolations(page), "axe on the guest's console").toStrictEqual([]);

    await page.goto("/app/vip");
    await expect(page.getByText(say("forbidden_for_guest"))).toBeVisible();
    expect(await seriousViolations(page), "axe on /app/vip for a guest").toStrictEqual([]);
    await page.goto("/app/campaigns");
    await expect(page.getByText(say("forbidden_for_guest"))).toBeVisible();
    expect(await seriousViolations(page), "axe on /app/campaigns for a guest").toStrictEqual([]);
  });
});
