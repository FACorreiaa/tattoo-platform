import { randomUUID } from "node:crypto";

import type { APIRequestContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { reseed } from "./global-setup.ts";
import {
  contextOptions,
  copy,
  emailWithSubject,
  latestEmail,
  navLinks,
  seriousViolations,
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

test.beforeEach(reseed);
// The specs after this one start from the seed too, with the hour's sign-in links back.
test.afterAll(reseed);

/** A tag that makes this run's campaign, and its mail, tell apart from any earlier run's. */
function runTag(): string {
  return randomUUID().slice(0, 8);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

async function clientId(request: APIRequestContext, name: string): Promise<string> {
  const response = await request.get(`/api/clients?q=${encodeURIComponent(name)}`);
  const body: unknown = await response.json();
  const items = isRecord(body) && Array.isArray(body["items"]) ? body["items"] : [];
  const found: unknown = items.find((item: unknown) => isRecord(item) && item["name"] === name);
  const id = isRecord(found) ? found["id"] : undefined;
  if (typeof id !== "string") {
    throw new TypeError(`the seed has no client named ${name}`);
  }
  return id;
}

interface Draft {
  channel: "email" | "whatsapp";
  name: string;
  tiers: readonly string[];
  untiered: boolean;
  subject?: string;
  body: string;
}

/** Fills the composer at `/app/campaigns/new` and saves the draft; ends on its page, with the preview. */
async function composeDraft(page: Page, draft: Draft): Promise<void> {
  await page.goto("/app/campaigns/new");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("campaign_new_title"));
  await page.getByLabel(say("campaign_kind_label")).selectOption("promo");
  await page.getByLabel(say("campaign_channel_label")).selectOption(draft.channel);
  await page.getByLabel(say("campaign_name_label"), { exact: true }).fill(draft.name);
  const audience = page.getByRole("group", { name: say("campaign_audience_label") });
  const labels = draft.untiered ? [...draft.tiers, say("campaign_audience_untiered")] : draft.tiers;
  for (const label of labels) {
    // The input is visually hidden: a person taps the row, its label included.
    // oxlint-disable-next-line eslint/no-await-in-loop -- one checkbox after another
    await audience.getByText(label, { exact: true }).click();
    // oxlint-disable-next-line eslint/no-await-in-loop -- as above
    await expect(audience.getByRole("checkbox", { name: label, exact: true })).toBeChecked();
  }
  if (draft.subject !== undefined) {
    await page.getByLabel(say("campaign_subject_label")).fill(draft.subject);
  }
  await page.getByLabel(say("campaign_body_label")).fill(draft.body);
  expect(await seriousViolations(page), "axe on the composer").toStrictEqual([]);
  await page.getByRole("button", { name: say("campaign_save") }).click();
  await page.waitForURL(/\/app\/campaigns\/[\da-f-]{36}$/u);
  await expect(page.getByRole("heading", { level: 2, name: say("campaign_preview_title") })).toBeVisible();
}

/** The preview's count of clients a send would reach, as "Chega a {count} clientes." says it. */
async function eligible(page: Page): Promise<number> {
  const preview = page.getByRole("region", { name: say("campaign_preview_title") });
  const line = preview.getByText(/^Chega a \d+ clientes?\.$/u);
  await expect(line).toBeVisible();
  return Number(/\d+/u.exec((await line.textContent()) ?? "")?.[0]);
}

/** The number a term list (`dl`) shows for the term `label`. */
async function termValue(page: Page, label: string): Promise<number> {
  const value = page.locator("dl > div", { has: page.getByText(label, { exact: true }) }).locator("dd");
  await expect(value).toHaveText(/^\d+$/u);
  return Number(await value.textContent());
}

/** "Enviar", then the confirm dialog's "Enviar"; ends on the sent campaign's summary. */
async function send(page: Page, name: string, count: number): Promise<void> {
  await page.getByRole("button", { name: say("campaign_send") }).click();
  const dialog = page.getByRole("dialog", {
    name: say(count === 1 ? "campaign_send_confirm_one" : "campaign_send_confirm_other", { count: String(count) }),
  });
  await expect(dialog).toBeVisible();
  expect(await seriousViolations(page), "axe on the send dialog").toStrictEqual([]);
  await dialog.getByRole("button", { name: say("campaign_send_confirm_action") }).click();
  await expect(page.getByRole("heading", { level: 2, name: say("campaign_counts_title") })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(name);
}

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
    // Sent in the same transaction as the Gold and Black jobs: by now a Silver message would be here too.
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
    expect(await termValue(page, say("campaign_counts_queued"))).toBe(0);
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
      await page.goto(`/app/clients/${await clientId(page.request, GOLD.name)}`);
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
