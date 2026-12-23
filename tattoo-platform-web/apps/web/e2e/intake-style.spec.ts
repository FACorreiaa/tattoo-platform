import type { Page, Route } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Studio } from "./fixtures/images.ts";
import { deleteAllPosts, landscapeJpeg, portraitJpeg, publishPost, signedInStudio } from "./fixtures/images.ts";
import { styleGroups } from "./fixtures/tags.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// The intake's first step (Phase 2b): the studio's own work in a style, before a visitor asks for one. The
// posts are the spec's own, deleted at the end. Nothing is sent, so the hour's submits are left alone.
const say = copy("pt-PT");
const FORM = "/demo/intake";
const POSTS = "**/api/public/studios/demo/posts*";
const STYLE = "Fineline";

test.beforeEach(reseed);
test.afterAll(reseed);

/** Three posts in `STYLE`, more than a phone is wide, the portrait one last: the newest comes first. */
async function publishThree(page: Page, studio: Studio): Promise<void> {
  const groups = await styleGroups(page.request);
  const values = groups.flatMap((group) => group.values);
  const styleIds = values.filter(({ name }) => name === STYLE).map(({ id }) => id);
  const landscape = await landscapeJpeg(page, 20, "A");
  const portrait = await portraitJpeg(page, 200, "B");
  await publishPost(studio, { caption: "", styleIds, images: [{ jpeg: landscape, alt: "Andorinha deitada" }] });
  await publishPost(studio, { caption: "", styleIds, images: [{ jpeg: landscape, alt: "Andorinha ao lado" }] });
  await publishPost(studio, { caption: "", styleIds, images: [{ jpeg: portrait, alt: "Andorinha em pé" }] });
}

test("a visitor sees the studio's work in a style before asking for it", async ({ browser, page }, testInfo) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  const studio = await signedInStudio(page.request);
  await deleteAllPosts(studio);
  await publishThree(page, studio);

  const phone = await browser.newContext(contextOptions(testInfo.project.use));
  try {
    const visitor = await phone.newPage();
    const waiting: Route[] = [];
    let isHeld = true;
    await visitor.route(POSTS, async (route) => {
      if (isHeld) {
        waiting.push(route);
      } else {
        await route.continue();
      }
    });
    await visitor.goto(FORM);
    await expect(visitor.getByRole("heading", { level: 1, name: say("intake_step_style") })).toBeVisible();
    await visitor.getByRole("radio", { name: STYLE, exact: true }).click();
    const confirm = visitor.getByRole("button", { name: say("intake_style_confirm") });
    const before = await confirm.boundingBox();
    await expect.poll(() => waiting.length).toBeGreaterThan(0);
    isHeld = false;
    await Promise.all(waiting.map((route) => route.continue()));
    const works = visitor.getByRole("img", { name: /^Andorinha/u });
    await expect(works).toHaveCount(3);
    await expect(works.first()).toHaveAccessibleName("Andorinha em pé");
    expect(await confirm.boundingBox(), "the buttons, once the pictures are there").toStrictEqual(before);
    const widths = await visitor.evaluate(() => [document.documentElement.scrollWidth, screen.width]);
    expect(widths[0], "the page, which only the row of pictures scrolls in").toBe(widths[1]);
    expect(await seriousViolations(visitor), "axe on a style's work").toStrictEqual([]);

    // Each post opens beside the form, which stays.
    const opened = phone.waitForEvent("page");
    await visitor.getByRole("link", { name: /^Andorinha em pé/u }).click();
    const beside = await opened;
    await beside.waitForURL("**/demo/p/*");
    const url = beside.url();
    await beside.close();

    // An in-app browser opens it in the same tab: the way back finds the style and its work.
    await visitor.goto(url);
    await visitor.goBack();
    await expect(visitor.getByRole("radio", { name: STYLE, exact: true })).toBeChecked();
    await expect(works).toHaveCount(3);
    await confirm.click();
    await expect(visitor.getByRole("heading", { level: 1, name: say("intake_step_idea") })).toBeVisible();
  } finally {
    await phone.close();
    await deleteAllPosts(studio);
  }
});
