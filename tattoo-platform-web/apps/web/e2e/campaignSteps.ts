import { randomUUID } from "node:crypto";

import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { copy } from "./support.ts";

// The steps the campaign journeys share (`campaigns.spec.ts`): compose a draft, read its preview, send.

const say = copy("pt-PT");

const CAMPAIGN_PAGE = /\/app\/campaigns\/(?<id>[\da-f-]{36})$/u;

/** A tag that makes this run's campaign, and its mail, tell apart from any earlier run's. */
function runTag(): string {
  return randomUUID().slice(0, 8);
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
  await page.waitForURL(CAMPAIGN_PAGE);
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

export type { Draft };
export { CAMPAIGN_PAGE, composeDraft, eligible, runTag, send, termValue };
