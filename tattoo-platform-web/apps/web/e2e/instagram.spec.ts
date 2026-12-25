import type { Locator, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { deleteAllPosts, photoOf, publishPost, signedInStudio } from "./fixtures/images.ts";
import { reseed } from "./global-setup.ts";
import { copy, signIn } from "./support.ts";

// The studio's Instagram, on a phone, against the API's fake one, which takes every post and shows it at once.
const say = copy("pt-PT");
/** The page asks every 3 s what became of a post, and the photos' copies come first. */
const JOB_MS = 20_000;
const STUDIO = "/app/studio";
const INSTAGRAM_ACCOUNT = "@tp.demo.estudio";
/** 3:4 and 9:16, as a phone takes them, at 900 px wide. */
const UPRIGHT = 1200;
const TALL = 1600;

test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 });
// Leaves no Instagram connected, whether or not the test passed.
test.afterAll(reseed);

/** The page fits the phone, and axe finds nothing serious in either mode. */
async function check(page: Page, what: string): Promise<void> {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(wide, `${what} does not scroll sideways`).toBe(0);
  expect(await seriousViolations(page), `axe on ${what}`).toStrictEqual([]);
}

function instagram(page: Page): Locator {
  return page.getByRole("region", { name: say("instagram_title"), exact: true });
}

async function connectInstagram(page: Page): Promise<void> {
  await page.goto(STUDIO);
  await expect(instagram(page).getByText(say("instagram_lead"))).toBeVisible();
  await check(page, "an Instagram to connect");
  await instagram(page)
    .getByRole("button", { name: say("instagram_connect"), exact: true })
    .click();
  await expect(instagram(page).getByText(say("instagram_said_connected"))).toBeVisible();
  await expect(page.getByRole("heading", { name: say("instagram_title"), exact: true })).toBeFocused();
  await expect(page).toHaveURL(new RegExp(`${STUDIO}$`, "u"));
  await expect(instagram(page).getByText(say("instagram_account", { account: INSTAGRAM_ACCOUNT }))).toBeVisible();
  await check(page, "a connected Instagram");
}

/** Sends the post of `address`, looks at its preview on the way, and waits for the link to it. */
async function crosspost(page: Page, address: string): Promise<void> {
  await page.goto(address);
  const publish = instagram(page).getByRole("button", { name: say("instagram_publish"), exact: true });
  await publish.click();
  const photo = instagram(page)
    .getByRole("list", { name: say("instagram_preview") })
    .getByRole("img");
  const box = await photo.boundingBox();
  // 3:4 is shown at 4:5, the tallest Instagram takes.
  expect((box?.width ?? 0) / (box?.height ?? 1)).toBeCloseTo(0.8, 1);
  await expect(instagram(page).getByLabel(say("instagram_caption_label"))).toHaveValue("Fineline no braço");
  await check(page, "a post about to go to Instagram");
  await instagram(page)
    .getByRole("button", { name: say("instagram_send"), exact: true })
    .click();
  const link = instagram(page).getByRole("link", { name: say("instagram_view") });
  await expect(link).toBeVisible({ timeout: JOB_MS });
  await expect(link).toHaveAttribute("href", /^https:\/\/www\.instagram\.com\//u);
  await check(page, "a post that is on Instagram");
}

test("the owner connects Instagram and publishes a post there once; a photo that is too tall is refused", async ({
  page,
}) => {
  test.slow();
  await signIn(page, say);
  await page.waitForURL("**/app");
  const studio = await signedInStudio(page.request);
  const images = [{ jpeg: await photoOf(page, UPRIGHT, 20), alt: "Um ramo em linha fina" }];
  const upright = await publishPost(studio, { caption: "Fineline no braço", images });
  const tall = await publishPost(studio, { caption: "Costas", images: [{ jpeg: await photoOf(page, TALL, 200) }] });

  await page.goto(`/app/portfolio/${upright}`);
  await expect(instagram(page).getByText(say("instagram_connect_first"))).toBeVisible();
  await connectInstagram(page);
  await crosspost(page, `/app/portfolio/${upright}`);
  await page.reload();
  await expect(instagram(page).getByText(say("instagram_published"))).toBeVisible();
  await expect(instagram(page).getByRole("button")).toHaveCount(0);

  await page.goto(`/app/portfolio/${tall}`);
  await expect(instagram(page).getByText(say("instagram_problem_shape", { number: "1" }))).toBeVisible();
  await expect(instagram(page).getByRole("button")).toHaveCount(0);
  await check(page, "a post Instagram does not take");

  await page.goto(STUDIO);
  await instagram(page)
    .getByRole("button", { name: say("instagram_disconnect"), exact: true })
    .click();
  await page
    .getByRole("dialog", { name: say("instagram_disconnect_title") })
    .getByRole("button", { name: say("instagram_disconnect"), exact: true })
    .click();
  await expect(instagram(page).getByText(say("instagram_said_disconnected"))).toBeVisible();
  await deleteAllPosts(studio);
});
