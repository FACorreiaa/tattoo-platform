import type { APIRequestContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { copy, signIn } from "./support.ts";

const say = copy("pt-PT");
// No other spec touches this seeded client, and Task 10's tier spread leaves it out.
const CLIENT = "Tiago Carvalho";
/** The default tiers (vip.DefaultTiers), entered through the editor when the studio has none yet. */
const DEFAULT_TIERS = [
  { name: "Bronze", minScore: "50", discountPct: "0" },
  { name: "Silver", minScore: "150", discountPct: "5" },
  { name: "Gold", minScore: "350", discountPct: "10" },
  { name: "Black", minScore: "700", discountPct: "15" },
] as const;
const RECOMPUTE_TIMEOUT_MS = 5000;

interface Tier {
  name: string;
}

interface RankingEntry {
  client: { id: string };
  tier: Tier | null;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** The `items` of a `{items, total}` answer, each checked to be an object. */
async function items(request: APIRequestContext, path: string): Promise<Record<string, unknown>[]> {
  const response = await request.get(`/api${path}`);
  const body: unknown = await response.json();
  if (!response.ok() || !isRecord(body) || !Array.isArray(body["items"])) {
    throw new Error(`GET ${path} answered ${response.status()}`);
  }
  return body["items"].filter((item) => isRecord(item));
}

async function activeTenantId(request: APIRequestContext): Promise<string> {
  const response = await request.get("/api/me");
  const body: unknown = await response.json();
  const id = isRecord(body) ? body["activeTenantId"] : undefined;
  if (typeof id !== "string") {
    throw new TypeError("GET /me has no activeTenantId");
  }
  return id;
}

async function clientId(request: APIRequestContext, name: string): Promise<string> {
  const found = await items(request, `/clients?q=${encodeURIComponent(name)}`);
  const id = found.find((item) => item["name"] === name)?.["id"];
  if (typeof id !== "string") {
    throw new TypeError(`the seed has no client named ${name}`);
  }
  return id;
}

/**
 * Voids what earlier runs recorded for the client, through the API as the signed-in owner, so the run
 * starts from zero points: events survive a reseed, and each run would otherwise climb a tier.
 */
async function voidLedger(request: APIRequestContext, id: string, tenantId: string): Promise<void> {
  const ledger = await items(request, `/clients/${id}/events`);
  const open = ledger.filter((event) => event["voided"] === false);
  for (const event of open) {
    const eventId = String(event["id"]);
    // oxlint-disable-next-line eslint/no-await-in-loop -- one void at a time keeps the ledger's order
    const response = await request.post(`/api/clients/${id}/events/${eventId}/void`, {
      headers: { "X-Tp-Tenant": tenantId },
    });
    expect(response.status(), `void ${eventId}`).toBe(204);
  }
}

/** Until Task 10 seeds tiers, a fresh studio has none: the owner enters the defaults in the editor. */
async function ensureTiers(page: Page): Promise<void> {
  const tiers = await items(page.request, "/vip/tiers");
  if (tiers.length > 0) {
    return;
  }
  await page.goto("/app/vip/tiers");
  for (const [index, tier] of DEFAULT_TIERS.entries()) {
    if (index > 0) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- rows are added one after another
      await page.getByRole("button", { name: say("tiers_add") }).click();
    }
    const row = page.getByRole("group", { name: say("tiers_row_legend", { rank: String(index + 1) }) });
    // oxlint-disable-next-line eslint/no-await-in-loop -- as above
    await row.getByLabel(say("tiers_name_label")).fill(tier.name);
    // oxlint-disable-next-line eslint/no-await-in-loop -- as above
    await row.getByLabel(say("tiers_min_label")).fill(tier.minScore);
    // oxlint-disable-next-line eslint/no-await-in-loop -- as above
    await row.getByLabel(say("tiers_discount_label")).fill(tier.discountPct);
  }
  await page.getByRole("button", { name: say("tiers_save") }).click();
  await expect(page.getByText(say("tiers_saved"))).toBeVisible();
}

function isRankingEntry(value: Record<string, unknown>): value is Record<string, unknown> & RankingEntry {
  const { client, tier } = value;
  return isRecord(client) && typeof client["id"] === "string" && (tier === null || isRecord(tier));
}

/** The client's tier as `/vip/ranking` reports it, once the background recompute has given it one. */
async function rankedTier(request: APIRequestContext, id: string): Promise<string | undefined> {
  const ranking = await items(request, "/vip/ranking?view=active");
  const entries = ranking.filter((entry) => isRankingEntry(entry));
  const tier = entries.find((entry) => entry.client.id === id)?.tier;
  return tier === null || tier === undefined ? undefined : tier.name;
}

test("the owner records a €400 session and the client's badge follows; the ranking lists the client", async ({
  page,
}) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  const tenantId = await activeTenantId(page.request);
  await ensureTiers(page);
  const id = await clientId(page.request, CLIENT);
  await voidLedger(page.request, id, tenantId);

  await page.goto(`/app/clients/${id}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(CLIENT);
  await page.getByLabel(say("record_kind_label")).selectOption("session");
  await page.getByLabel(say("record_value_label")).fill("400,00");
  // Exact: the consent section has "Registar consentimento de …" buttons too.
  await page.getByRole("button", { name: say("record_submit"), exact: true }).click();
  await expect(page.getByText(say("record_saved"))).toBeVisible();

  // 40 for the session and 40 for €400 spent: 80 points, Bronze with the default tiers.
  await expect
    .poll(() => rankedTier(page.request, id), { timeout: RECOMPUTE_TIMEOUT_MS, intervals: [250, 500] })
    .toBeDefined();
  const tierName = (await rankedTier(page.request, id)) ?? "";
  await page.reload();
  const title = page.getByRole("heading", { level: 1 }).locator("..");
  await expect(title.getByText(tierName, { exact: true })).toBeVisible();
  await expect(page.getByTestId("event-row").first()).toContainText(say("event_kind_session"));
  expect(await seriousViolations(page), "axe on the client page with activity").toStrictEqual([]);

  await page.goto("/app/vip");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("vip_title"));
  await expect(page.getByRole("link", { name: CLIENT })).toBeVisible();
  await expect(page.getByRole("table", { name: say("distribution_caption") })).toBeAttached();
  expect(await seriousViolations(page), "axe on /app/vip").toStrictEqual([]);

  await page.getByRole("radio", { name: say("vip_view_tattooed") }).click();
  await expect(page.getByRole("radio", { name: say("vip_view_tattooed") })).toBeChecked();
  await expect(page.getByRole("link", { name: CLIENT })).toBeVisible();

  await page.getByRole("link", { name: say("tiers_edit") }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("tiers_title"));
  await expect(page.getByRole("button", { name: say("tiers_save") })).toBeVisible();
  expect(await seriousViolations(page), "axe on /app/vip/tiers").toStrictEqual([]);
  await page.getByRole("link", { name: say("tiers_back") }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("vip_title"));
});
