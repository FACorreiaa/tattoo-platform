import type { BrowserContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Studio } from "./fixtures/images.ts";
import { deleteAllPosts, landscapeJpeg, publishPost, signedInStudio, uploadImage } from "./fixtures/images.ts";
import { contextOptions, copy, navLinks, signIn } from "./support.ts";

// The console home: the navigation leads with the day's work, and so does the home, before the studio's newest
// published posts. One owner sign-in for the file.

const say = copy("pt-PT");
const DEMO_STUDIO = "Estúdio Tinta Demo";
/** Unique per run, so a post from an earlier run never satisfies an assertion. */
const RUN = Date.now().toString(36);
const PUBLISHED = Array.from({ length: 7 }, (_unused, index) => `Casa ${RUN} ${index + 1}`);
const DRAFT = `Rascunho ${RUN}`;

test.describe.configure({ mode: "serial" });

const made: { owner?: BrowserContext; studio?: Studio } = {};

function ownerPage(): Promise<Page> {
  if (made.owner === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return made.owner.newPage();
}

test.beforeAll(async ({ browser }, testInfo) => {
  testInfo.setTimeout(120_000);
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  made.studio = await signedInStudio(page.request);
  await deleteAllPosts(made.studio);
  // Seven published, oldest first, then a draft made last: the strip shows the newest six published.
  for (const [index, title] of PUBLISHED.entries()) {
    // oxlint-disable-next-line no-await-in-loop -- one canvas, drawn in turn
    const jpeg = await landscapeJpeg(page, index * 50, String(index + 1));
    // oxlint-disable-next-line no-await-in-loop -- published in order, so each is newer than the last
    await publishPost(made.studio, { title, caption: "", images: [{ jpeg }] });
  }
  const mediaId = await uploadImage(made.studio, "post", await landscapeJpeg(page, 300, "R"));
  const draft = await made.studio.request.post("/api/posts", {
    headers: made.studio.headers,
    data: { title: DRAFT, caption: "", media: [{ mediaId }], publish: false },
  });
  expect(draft.ok(), "POST /posts (draft)").toBe(true);
  await page.close();
});

test.afterAll(async () => {
  if (made.studio !== undefined) {
    await deleteAllPosts(made.studio);
  }
  await made.owner?.close();
});

test("the owner's navigation leads with the day's work and ends with what the public sees", async () => {
  const page = await ownerPage();
  await page.goto("/app");
  expect(await navLinks(page, say)).toStrictEqual([
    say("nav_home"),
    say("nav_agenda"),
    say("nav_intakes"),
    say("nav_clients"),
    say("nav_vip"),
    say("nav_campaigns"),
    say("nav_insights"),
    say("nav_polls"),
    say("nav_portfolio"),
    say("nav_styles"),
    say("nav_guests"),
    say("nav_studio"),
  ]);
  await page.close();
});

test("the home names the studio, links to its page, and shows the six newest published posts", async () => {
  const page = await ownerPage();
  await page.goto("/app");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DEMO_STUDIO);
  await expect(page.getByRole("link", { name: say("profile_view_page") })).toHaveAttribute("href", "/demo");

  const recent = page.getByRole("region", { name: say("home_recent_title") });
  const tiles = recent.getByRole("list").getByRole("link");
  await expect(tiles).toHaveCount(6);
  // Newest first, each named by its title; the oldest published post and the draft are not in the strip.
  // Each tile is the post's first image on the console's media path, and opens the post in the console.
  for (const [index, title] of PUBLISHED.slice(1).toReversed().entries()) {
    const tile = tiles.nth(index);
    // oxlint-disable-next-line no-await-in-loop -- six tiles, read in turn
    await expect(tile).toHaveAccessibleName(title);
    // oxlint-disable-next-line no-await-in-loop -- as above
    await expect(tile).toHaveAttribute("href", /^\/app\/portfolio\/[0-9a-f-]{36}$/u);
    // oxlint-disable-next-line no-await-in-loop -- as above
    await expect(tile.getByRole("img")).toHaveAttribute("src", /^\/api\/media\/[0-9a-f-]{36}\//u);
  }
  await expect(page.getByText(DRAFT)).toHaveCount(0);
  // The staff's day leads, and the client list has a page of its own.
  const today = page.getByRole("region", { name: say("agenda_today"), exact: true });
  await expect(today.getByRole("link")).toHaveCount(4);
  await expect(page.getByTestId("client-row")).toHaveCount(0);
  expect(await seriousViolations(page), "axe on /app").toStrictEqual([]);
  await page.close();
});

test("the home's one accent action opens a new post", async () => {
  const page = await ownerPage();
  await page.goto("/app");
  const accent = page.getByRole("link", { name: say("portfolio_new") });
  await expect(accent).toHaveCount(1);
  await accent.click();
  await expect(page).toHaveURL("/app/portfolio/new");
  await page.close();
});

for (const width of [320, 390]) {
  test(`the home and the agenda hold at twice the text size (${width} px)`, async () => {
    const page = await ownerPage();
    await page.setViewportSize({ width, height: 800 });
    for (const path of ["/app", "/app/agenda"]) {
      // oxlint-disable-next-line no-await-in-loop -- one page after another
      await page.goto(path);
      // oxlint-disable-next-line no-await-in-loop -- as above
      await page.addStyleTag({ content: "html { font-size: 200% }" });
      // oxlint-disable-next-line no-await-in-loop -- as above
      await page.waitForLoadState("networkidle");
      // The page's own width, not `innerWidth`, which grows with what overflows on a phone.
      // oxlint-disable-next-line no-await-in-loop -- as above
      const wide = await page.evaluate(() => document.documentElement.scrollWidth);
      expect(wide, `${path}: how wide it is`).toBeLessThanOrEqual(width);
    }
    await page.close();
  });
}
