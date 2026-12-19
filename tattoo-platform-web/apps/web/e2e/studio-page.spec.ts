import type { BrowserContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Studio } from "./fixtures/images.ts";
import {
  coverJpeg,
  deleteAllPosts,
  landscapeJpeg,
  logoJpeg,
  portraitJpeg,
  publishPost,
  setProfile,
  signedInStudio,
  uploadImage,
} from "./fixtures/images.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// The demo studio's public page with a real profile and gallery, made through the API as its owner
// would. One sign-in for the whole file: the tests run in order on the owner's context, and the first
// ones see exactly 12 posts, one page.

const say = copy("pt-PT");
const STUDIO_NAME = "Estúdio Tinta Demo";
/** The seed's guest, whose confirmed spot is announced. */
const GUEST = "@tp.demo.guest";
const PAGE_SIZE = 12;
const PORTRAIT_TITLE = "Retrato";
const PORTRAIT_ALT = "Rosa de perfil no antebraço, fotografada ao alto";
const PAIR_TITLE = "Duas sessões";

test.describe.configure({ mode: "serial" });

/** What the setup made, for the tests: the owner's signed-in context and the ids they look for. */
const made: { owner?: BrowserContext; studio?: Studio; portraitId: string; coverId: string } = {
  portraitId: "",
  coverId: "",
};

function ownerStudio(): Studio {
  if (made.studio === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return made.studio;
}

/** Publishes `count` single-image landscape posts, oldest first, titled by number. */
async function publishLandscapes(page: Page, from: number, count: number): Promise<void> {
  for (let index = from; index < from + count; index += 1) {
    // oxlint-disable-next-line no-await-in-loop -- posts are dated in the order they are published
    const jpeg = await landscapeJpeg(page, (index * 29) % 360, String(index));
    // oxlint-disable-next-line no-await-in-loop -- posts are dated in the order they are published
    await publishPost(ownerStudio(), { title: `Trabalho ${index}`, caption: "", images: [{ jpeg }] });
  }
}

test.beforeAll(async ({ browser }, testInfo) => {
  testInfo.setTimeout(120_000);
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  const studio = await signedInStudio(page.request);
  made.studio = studio;

  await deleteAllPosts(studio);
  made.coverId = await uploadImage(studio, "cover", await coverJpeg(page));
  const logoMediaId = await uploadImage(studio, "logo", await logoJpeg(page));
  await setProfile(studio, {
    bio: "Tatuagem de linha fina e blackwork no centro de Lisboa.\nSó por marcação.",
    links: [
      { kind: "instagram", value: "tinta.demo" },
      { kind: "website", value: "https://tinta.example" },
      { kind: "email", value: "ola@tinta.example" },
    ],
    coverMediaId: made.coverId,
    logoMediaId,
  });

  await publishLandscapes(page, 1, PAGE_SIZE - 2);
  await publishPost(studio, {
    title: PAIR_TITLE,
    caption: "Primeira sessão em outubro.\nSegunda em dezembro, já cicatrizada.",
    credit: GUEST,
    images: [
      { jpeg: await landscapeJpeg(page, 150, "A") },
      { jpeg: await portraitJpeg(page, 190, "B"), alt: "A mesma peça, de perto" },
    ],
  });
  made.portraitId = await publishPost(studio, {
    title: PORTRAIT_TITLE,
    caption: "",
    images: [{ jpeg: await portraitJpeg(page, 330, "R"), alt: PORTRAIT_ALT }],
  });
  await page.close();
});

test.afterAll(async () => {
  await made.owner?.close();
});

test("the cover leads the page: the first image in view, loaded at once, and the only one preloaded", async ({
  page,
}) => {
  await page.goto("/demo");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(STUDIO_NAME);
  const hero = page.locator("img").first();
  await expect(hero).toBeInViewport();
  await expect(hero).toHaveAttribute("fetchpriority", "high");
  expect(await hero.getAttribute("loading")).not.toBe("lazy");
  await expect(hero).toHaveAttribute("src", new RegExp(`/api/public/media/demo/${made.coverId}/`, "u"));
  await expect(page.locator('link[rel="preload"][as="image"]')).toHaveCount(1);
  await expect(page.getByRole("link", { name: "Instagram @tinta.demo" })).toHaveAttribute(
    "href",
    "https://www.instagram.com/tinta.demo",
  );
});

test("a 2x phone loads the landscape cover's largest variant, which the 4:5 crop draws twice the screen wide", async ({
  browser,
}, testInfo) => {
  const phone = await browser.newContext({ ...contextOptions(testInfo.project.use), deviceScaleFactor: 2 });
  const page = await phone.newPage();
  await page.goto("/demo");

  const hero = page.locator("img").first();
  await expect(hero).toHaveJSProperty("complete", true);
  // The fixture cover is 1600 × 1000: its variants are 400, 800 and 1600 px wide.
  expect(await hero.evaluate((image: HTMLImageElement) => image.currentSrc)).toMatch(/\/1600\.jpg$/u);
  // The preload asks for the same variant, or the browser fetches the cover twice.
  const preload = page.locator('link[rel="preload"][as="image"]');
  await expect(preload).toHaveAttribute("imagesizes", (await hero.getAttribute("sizes")) ?? "");
  await expect(preload).toHaveAttribute("imagesrcset", (await hero.getAttribute("srcset")) ?? "");
  await phone.close();
});

// The hero pulls the name block up into the cover's fade. The fade is opaque at its foot, so text after
// the block must never start inside it, however short or long the name is. Without a logo the block is
// at its shortest. The names run from one line at both widths to two lines or more.
const SHORT_NAME = "Tinta";
const LONG_NAME = "Estúdio de Tatuagem Tinta Demo, Linha Fina e Blackwork em Lisboa";
const BIO_FIRST_LINE = "Tatuagem de linha fina e blackwork no centro de Lisboa.";

/** The demo studio's public answer, without its logo and under another name. */
async function withoutLogo(page: Page, name: string): Promise<void> {
  await page.route("**/api/public/studios/demo", async (route) => {
    const response = await route.fetch();
    const studio: unknown = await response.json();
    if (typeof studio !== "object" || studio === null || !("profile" in studio)) {
      throw new Error(`GET /public/studios/demo answered ${JSON.stringify(studio)}`);
    }
    const profile = Object.fromEntries(Object.entries(studio.profile ?? {}).filter(([key]) => key !== "logo"));
    await route.fulfill({ response, json: { ...studio, name, profile } });
  });
}

/** Whether the bio's first line is what is painted there, and where its top sits against the fade's foot. */
async function bioAgainstFade(page: Page): Promise<{ painted: boolean; gap: number }> {
  const bio = page.locator("p", { hasText: BIO_FIRST_LINE });
  const fade = page.locator('section[aria-labelledby="studio-name"] [aria-hidden="true"]').first();
  const fadeBox = await fade.boundingBox();
  const painted = await bio.evaluate((element) => {
    const box = element.getBoundingClientRect();
    const lineHeight = Number(getComputedStyle(element).lineHeight.replace(/px$/u, ""));
    const hit = document.elementFromPoint(box.left + lineHeight, box.top + lineHeight / 2);
    return hit !== null && element.contains(hit);
  });
  const bioBox = await bio.boundingBox();
  return { painted, gap: (bioBox?.y ?? 0) - ((fadeBox?.y ?? 0) + (fadeBox?.height ?? 0)) };
}

for (const viewport of [
  { width: 1280, height: 800 },
  { width: 390, height: 844 },
]) {
  for (const name of [SHORT_NAME, STUDIO_NAME, LONG_NAME]) {
    test(`the bio's first line is never under the hero's fade (${viewport.width} px, ${name.length}-character name)`, async ({
      browser,
    }, testInfo) => {
      const context = await browser.newContext({
        ...contextOptions(testInfo.project.use),
        viewport,
        colorScheme: "light",
      });
      const page = await context.newPage();
      await withoutLogo(page, name);
      await page.goto("/demo");

      await expect(page.getByRole("heading", { level: 1 })).toHaveText(name);
      await expect(page.locator("main img").first()).toHaveJSProperty("complete", true);
      const { painted, gap } = await bioAgainstFade(page);
      expect(painted, "the bio's first line is what is painted at its place").toBe(true);
      expect(gap, "the bio's top lies below the fade's foot").toBeGreaterThanOrEqual(0);
      await context.close();
    });
  }
}

test("an announced guest spot shows on the studio's page", async ({ page }) => {
  await page.goto("/demo");

  const spots = page.getByRole("list", { name: say("studio_guest_spots_label") });
  await expect(spots).toContainText(say("studio_guest_spot", { name: GUEST, dates: "" }).trimEnd());
});

test("a portrait photo's tile is taller than wide, and every tile has its size", async ({ page }) => {
  await page.goto("/demo");

  const tile = page.getByRole("link", { name: PORTRAIT_ALT });
  await tile.scrollIntoViewIfNeeded();
  await expect(tile.locator("img")).toHaveJSProperty("complete", true);
  const box = await tile.locator("img").boundingBox();
  expect(box?.height ?? 0).toBeGreaterThan(box?.width ?? 0);

  const gallery = page.getByRole("region", { name: say("studio_gallery_title") });
  const images = gallery.locator("img");
  await expect(images).toHaveCount(PAGE_SIZE);
  for (const image of await images.all()) {
    // oxlint-disable-next-line no-await-in-loop -- reads attributes, in order
    expect(Number(await image.getAttribute("width"))).toBeGreaterThan(0);
    // oxlint-disable-next-line no-await-in-loop -- reads attributes, in order
    expect(Number(await image.getAttribute("height"))).toBeGreaterThan(0);
  }
});

test("a tile opens its post page, and the back link returns to the studio", async ({ page }) => {
  await page.goto("/demo");

  await page.getByRole("link", { name: PORTRAIT_ALT }).click();
  await expect(page).toHaveURL(`/demo/p/${made.portraitId}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(PORTRAIT_TITLE);

  await page.getByRole("link", { name: say("post_back", { studio: STUDIO_NAME }) }).click();
  await expect(page).toHaveURL("/demo");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(STUDIO_NAME);
});

test("a post page shows every image in order, the caption's lines and the credit, and passes axe", async ({ page }) => {
  await page.goto("/demo");
  await page.getByRole("link", { name: PAIR_TITLE }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(PAIR_TITLE);
  await expect(page.locator("main img")).toHaveCount(2);
  expect(await page.locator("main img").nth(1).getAttribute("alt")).toBe("A mesma peça, de perto");
  await expect(page.getByText("Primeira sessão em outubro.")).toHaveText(
    "Primeira sessão em outubro.\nSegunda em dezembro, já cicatrizada.",
  );
  await expect(page.getByText(say("post_credit", { credit: GUEST }))).toBeVisible();
  expect(await seriousViolations(page), "axe on a post page").toStrictEqual([]);
});

test("'Ver mais' shows only past 12 posts, and loads the rest", async ({ page }) => {
  const more = page.getByRole("button", { name: say("studio_gallery_more") });
  const tiles = page.getByRole("region", { name: say("studio_gallery_title") }).getByRole("link");

  await page.goto("/demo");
  await expect(tiles).toHaveCount(PAGE_SIZE);
  await expect(more).toHaveCount(0);

  const ownerPage = await made.owner?.newPage();
  if (ownerPage === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  await publishLandscapes(ownerPage, PAGE_SIZE + 1, 1);
  await ownerPage.close();

  await page.reload();
  await expect(tiles).toHaveCount(PAGE_SIZE);
  await more.click();
  await expect(tiles).toHaveCount(PAGE_SIZE + 1);
  await expect(page.getByRole("link", { name: "Trabalho 1", exact: true })).toBeVisible();
  await expect(more).toHaveCount(0);
});

test("a studio with no profile and no posts shows its name and no gallery", async ({ page }) => {
  await page.goto("/outro");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Outro Estúdio");
  await expect(page.locator("main img")).toHaveCount(0);
  await expect(page.getByRole("region", { name: say("studio_gallery_title") })).toHaveCount(0);
  expect(await seriousViolations(page), "axe on /outro").toStrictEqual([]);
});

test("an unknown studio or post, or a malformed post id, gets the not-found page", async ({ page }) => {
  await page.goto("/nao-existe-estudio");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("studio_not_found_title"));

  const back = page.getByRole("link", { name: say("post_back", { studio: STUDIO_NAME }) });
  await page.goto("/demo/p/00000000-0000-4000-8000-000000000000");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("post_not_found_title"));
  await expect(back).toHaveAttribute("href", "/demo");

  // A truncated link is a post that is not there, with the same way back to the studio.
  await page.goto("/demo/p/3f2a1b0c-9d8e");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("post_not_found_title"));
  await expect(back).toHaveAttribute("href", "/demo");
});
