import { randomUUID } from "node:crypto";

import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// The poll journey, as the owner runs it from the phone the console is designed for first: make a poll,
// open it, copy the link for the story's sticker, let a follower vote from their own phone, read who
// voted, and make them a client. The question and the follower's handle are new on every run, because the
// demo studio keeps the polls earlier runs (and `poll.spec.ts`) left open, so no count of them is asserted.
// A vote is limited to 20 an hour per address in the API's memory: one vote per run, and a restart of the
// API between many runs.

const say = copy("pt-PT");
const PAGE_PATH = /\/app\/polls\/(?<id>[\da-f-]{36})$/u;

// The specs after this one start from the seed.
test.afterAll(reseed);

test("create, open, vote from a phone, see the voter and add them as a client", async ({ browser, page }, testInfo) => {
  const tag = randomUUID().slice(0, 8);
  const question = `Qual é o próximo flash? (${tag})`;
  const handle = `e2e.${tag}`;
  await signIn(page, say);
  await page.waitForURL("**/app");

  // Create: the editor says what is missing before it sends anything, then makes the draft.
  await page.goto("/app/polls");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("polls_title"));
  await page.getByRole("button", { name: say("polls_new") }).click();
  expect(await seriousViolations(page), "axe on the poll editor").toStrictEqual([]);
  await page.getByRole("button", { name: say("poll_editor_create") }).click();
  await expect(page.getByText(say("poll_error_question"))).toBeVisible();
  await page.getByLabel(say("poll_editor_question_label")).fill(question);
  await page.getByLabel(say("poll_editor_option_label", { number: "1" }), { exact: true }).fill("Rosas");
  await page.getByLabel(say("poll_editor_option_label", { number: "2" }), { exact: true }).fill("Cobras");
  await page.getByLabel(say("poll_editor_closes_on_label")).fill("2020-01-03");
  await page.getByRole("button", { name: say("poll_editor_create") }).click();
  await expect(page.getByText(say("poll_error_closes_on_range"))).toBeVisible();
  const lastDay = new Date(Date.now() + 7 * 86_400_000).toISOString().slice(0, 10);
  await page.getByLabel(say("poll_editor_closes_on_label")).fill(lastDay);
  await page.getByRole("button", { name: say("poll_editor_create") }).click();
  await page.waitForURL(PAGE_PATH);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(question);
  const pollId = PAGE_PATH.exec(page.url())?.groups?.["id"];
  expect(pollId).toBeDefined();
  await expect(page.getByLabel(say("poll_editor_closes_on_label"))).toHaveValue(lastDay);

  // Open: the draft's editor goes, and the link for the story takes its place.
  await page.getByRole("button", { name: say("poll_open") }).click();
  await expect(page.getByRole("button", { name: say("poll_link_copy") })).toBeVisible();
  await expect(page.getByLabel(say("poll_editor_question_label"))).toHaveCount(0);
  const day = new Intl.DateTimeFormat("pt-PT", { dateStyle: "long", timeZone: "UTC" }).format(new Date(lastDay));
  await expect(page.getByText(say("poll_closes_on", { date: day }))).toBeVisible();
  const link = await page.getByRole("textbox", { name: say("poll_link_field") }).inputValue();
  expect(new URL(link).pathname).toBe(`/demo/poll/${pollId}`);
  expect(await seriousViolations(page), "axe on the open poll").toStrictEqual([]);

  // Vote: a follower's own phone, with no session.
  const phone = await browser.newContext({
    ...contextOptions(testInfo.project.use),
    viewport: { width: 390, height: 844 },
  });
  const voter = await phone.newPage();
  await voter.goto(new URL(link).pathname);
  await expect(voter.getByRole("heading", { level: 1 })).toHaveText(question);
  await voter.getByRole("radio", { name: "Cobras" }).click();
  await voter.getByLabel(say("public_poll_handle_label")).fill(`@${handle}`);
  await voter.getByLabel(say("public_poll_name_label")).fill("Votante E2E");
  await voter.getByRole("button", { name: say("public_poll_submit") }).click();
  await expect(voter.getByRole("heading", { level: 1 })).toHaveText(say("public_poll_thanks_title"));
  await phone.close();

  // Results: the voter is there, with their handle and their option, and no client yet.
  await page.reload();
  const voters = page.getByRole("list", { name: say("poll_voters_title") });
  const row = voters.getByRole("listitem").filter({ hasText: handle });
  await expect(row).toContainText("Votante E2E");
  await expect(row).toContainText(say("poll_voter_chose", { option: "Cobras" }));
  expect(await seriousViolations(page), "axe on the results").toStrictEqual([]);

  // Add as client: the button gives way to a link to the new client.
  await row.getByRole("button", { name: say("poll_voter_add") }).click();
  await expect(row.getByRole("link", { name: say("poll_voter_client") })).toBeVisible();
  await expect(row.getByRole("button", { name: say("poll_voter_add") })).toHaveCount(0);
});
