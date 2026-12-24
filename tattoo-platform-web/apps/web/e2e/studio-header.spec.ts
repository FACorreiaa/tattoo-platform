import type { BrowserContext } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { deleteAllPosts, portraitJpeg, publishPost, signedInStudio } from "./fixtures/images.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// The header and the footer of the demo studio's page: what they lead to, and which button is in the ink. The seed
// has services and links but no posts, so the spec publishes one.

const say = copy("pt-PT");
const STUDIO_NAME = "Estúdio Tinta Demo";
const POST_ALT = "Andorinha no ombro";
const POST_HUE = 120;
const WIDE = { width: 1280, height: 800 };
const IN_THE_INK = /\bbg-primary\b/u;

const made: { owner?: BrowserContext } = {};

test.beforeAll(async ({ browser }, testInfo) => {
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  const studio = await signedInStudio(page.request);
  await deleteAllPosts(studio);
  await publishPost(studio, {
    title: "Andorinha",
    caption: "",
    images: [{ jpeg: await portraitJpeg(page, POST_HUE, "A"), alt: POST_ALT }],
  });
});

test.afterAll(async () => {
  const [page] = made.owner?.pages() ?? [];
  if (page !== undefined) {
    await deleteAllPosts(await signedInStudio(page.request));
  }
  await made.owner?.close();
});

test("on a wide screen the header stays, leads to the parts of the page, and takes over the hero's button", async ({
  browser,
}, testInfo) => {
  const context = await browser.newContext({ ...contextOptions(testInfo.project.use), viewport: WIDE });
  const page = await context.newPage();
  await page.goto("/demo");

  const header = page.getByRole("banner");
  const ask = header.getByRole("link", { name: say("intake_ask") });
  await expect(page.getByRole("main").getByRole("link", { name: say("intake_ask"), exact: true })).toBeInViewport();
  await expect(ask).not.toHaveClass(IN_THE_INK);

  await header.getByRole("link", { name: say("offer_title") }).click();
  await expect(page.getByRole("heading", { name: say("offer_title") })).toBeInViewport();
  await expect(ask).toBeInViewport();
  await expect(ask).toHaveClass(IN_THE_INK);

  await header.getByRole("link", { name: say("studio_gallery_title") }).click();
  await expect(page.getByRole("link", { name: POST_ALT })).toBeInViewport();
  await expect(page).toHaveURL("/demo");

  await header.getByRole("link", { name: STUDIO_NAME }).click();
  await expect(page.getByRole("heading", { level: 1 })).toBeInViewport();
  await expect(ask).not.toHaveClass(IN_THE_INK);

  const footer = page.getByRole("contentinfo");
  await expect(footer.getByRole("list", { name: say("studio_links_label") })).toBeVisible();
  await expect(footer.getByRole("link", { name: say("intake_ask") })).toBeVisible();
  expect(await seriousViolations(page), "axe on a wide studio page").toStrictEqual([]);
  await context.close();
});

test("a phone has the bar at its foot instead of the header, and one 'Pedir orçamento'", async ({ page }) => {
  await page.goto("/demo");

  await expect(page.getByRole("contentinfo")).toContainText(STUDIO_NAME);
  await expect(page.getByRole("banner")).toHaveCount(0);
  await expect(page.getByRole("link", { name: say("intake_ask"), exact: true })).toHaveCount(1);
});
