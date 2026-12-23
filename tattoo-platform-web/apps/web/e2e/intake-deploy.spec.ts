import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { landscapeJpeg } from "./fixtures/images.ts";
import { reseed } from "./global-setup.ts";
import { copy } from "./support.ts";

// The public form left open across a deploy: the server no longer has the code that it has not fetched yet.
// Nothing here is submitted, so none of the hour's five submits is spent.
const say = copy("pt-PT");
/** The upload's code, in development and in a build. */
const UPLOAD_CODE = /\/sendReference[^/]*\.(?:js|ts)/u;
const IDEA = "Uma andorinha em voo, linha fina.";
const HUE = 200;

test.beforeEach(reseed);
test.afterAll(reseed);

async function toIdea(page: Page): Promise<void> {
  await page.goto("/demo/intake");
  await page.getByRole("button", { name: say("intake_style_unsure") }).click();
  await expect(page.getByRole("heading", { level: 1, name: say("intake_step_idea") })).toBeVisible();
}

async function addImage(page: Page): Promise<void> {
  const buffer = await landscapeJpeg(page, HUE, "A");
  await page.getByLabel(say("intake_refs_add")).setInputFiles([{ name: "a.jpg", mimeType: "image/jpeg", buffer }]);
}

test("an image whose code is gone asks for a reload, which keeps the answers and sends it", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(UPLOAD_CODE, (route) => route.fulfill({ status: 404, body: "" }));
  await toIdea(page);
  await page.getByLabel(say("intake_idea_label")).fill(IDEA);
  await addImage(page);
  await expect(page.getByRole("alert").filter({ hasText: say("intake_refs_error_reload") })).toBeVisible();
  expect(await seriousViolations(page), "axe on an image that needs a reload").toStrictEqual([]);
  expect(errors, "errors nobody caught").toStrictEqual([]);

  await page.unroute(UPLOAD_CODE);
  await page.reload();
  await expect(page.getByLabel(say("intake_idea_label"))).toHaveValue(IDEA);
  await expect(page.getByText(say("intake_refs_cut_one"))).toBeVisible();
  await addImage(page);
  await expect(page.getByText(say("intake_refs_sent"))).toBeVisible();
});

test("an image goes after a deploy when the step was open before it", async ({ page }) => {
  const arrived = page.waitForResponse(UPLOAD_CODE);
  await toIdea(page);
  const code = await arrived;
  await code.finished();
  await page.route(UPLOAD_CODE, (route) => route.fulfill({ status: 404, body: "" }));
  await addImage(page);
  await expect(page.getByText(say("intake_refs_sent"))).toBeVisible();
});
