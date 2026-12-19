import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Studio } from "./fixtures/images.ts";
import { signedInStudio } from "./fixtures/images.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// The public poll page, as someone arriving from an Instagram story sees it: no session, no personal
// link. The seed has no poll, so the spec makes and opens its own through the API, as the owner would,
// with a question no other run used. One vote per run: the API takes 20 an hour from one address.

const say = copy("pt-PT");
const STUDIO_NAME = "Estúdio Tinta Demo";
const OPTIONS = ["Rosas e punhais", "Cobras", "Lettering"] as const;
const CHOSEN = "Cobras";

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** A poll made and opened by the studio's owner. Returns its id. */
async function openPoll(studio: Studio, question: string): Promise<string> {
  const created = await studio.request.post("/api/polls", {
    headers: studio.headers,
    data: { question, options: OPTIONS.map((label) => ({ label })) },
  });
  const poll: unknown = await created.json().catch(() => undefined);
  if (!created.ok() || !isRecord(poll) || typeof poll["id"] !== "string") {
    throw new Error(`POST /polls answered ${created.status()}: ${JSON.stringify(poll)}`);
  }
  const opened = await studio.request.post(`/api/polls/${poll["id"]}/open`, { headers: studio.headers });
  if (!opened.ok()) {
    throw new Error(`POST /polls/${poll["id"]}/open answered ${opened.status()}`);
  }
  return poll["id"];
}

/** The owner signs in, in a context of their own, and opens a poll; the visitor's page stays signed out. */
async function pollOf(page: Page, question: string): Promise<string> {
  await signIn(page, say);
  await page.waitForURL("**/app");
  return openPoll(await signedInStudio(page.request), question);
}

test("a visitor votes with an Instagram handle, and is thanked", async ({ browser, page }, testInfo) => {
  const question = `Qual é o próximo flash? (${Date.now()})`;
  const owner = await browser.newContext(contextOptions(testInfo.project.use));
  const pollId = await pollOf(await owner.newPage(), question);
  await owner.close();

  await page.goto(`/demo/poll/${pollId}`);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(question);
  await expect(page.getByText(STUDIO_NAME)).toBeVisible();
  await expect(page.getByRole("radio")).toHaveCount(OPTIONS.length);
  // Who sees the vote is said under the handle, before anything is sent.
  await expect(page.getByText(say("public_poll_handle_hint"))).toBeVisible();
  expect(await seriousViolations(page), "axe on the poll").toStrictEqual([]);

  // Nothing chosen, nothing typed: the form says what is missing, in words, and sends nothing.
  await page.getByRole("button", { name: say("public_poll_submit") }).click();
  await expect(page.getByText(say("public_poll_error_option"))).toBeVisible();
  await expect(page.getByText(say("public_poll_error_handle"))).toBeVisible();
  expect(await seriousViolations(page), "axe on the poll with its errors").toStrictEqual([]);

  await page.getByRole("radio", { name: CHOSEN }).click();
  await page.getByLabel(say("public_poll_handle_label")).fill("@E2E.Votante");
  await page.getByLabel(say("public_poll_name_label")).fill("Votante");
  const answered = page.waitForResponse((response) => response.url().endsWith(`/polls/${pollId}/vote`));
  await page.getByRole("button", { name: say("public_poll_submit") }).click();
  const vote = await answered;

  expect(vote.status()).toBe(200);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("public_poll_thanks_title"));
  await expect(page.getByRole("radio")).toHaveCount(0);
  expect(await seriousViolations(page), "axe on the thank-you").toStrictEqual([]);

  await page.getByRole("link", { name: say("public_poll_studio_link", { studio: STUDIO_NAME }) }).click();
  await expect(page).toHaveURL(/\/demo$/u);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(STUDIO_NAME);
});

test("a poll that does not exist gets the not-found page", async ({ page }) => {
  await page.goto("/demo/poll/50000000-0000-4000-8000-000000000001");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("public_poll_not_found_title"));
  expect(await seriousViolations(page), "axe on a missing poll").toStrictEqual([]);
});
