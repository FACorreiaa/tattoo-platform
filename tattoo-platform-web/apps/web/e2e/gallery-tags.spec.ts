import type { BrowserContext, Locator, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { chip, choose, filterButton, tile } from "./fixtures/gallery.ts";
import type { Studio } from "./fixtures/images.ts";
import { deleteAllPosts, landscapeJpeg, publishPost, signedInStudio } from "./fixtures/images.ts";
import { ownValue, styleGroups } from "./fixtures/tags.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// The public gallery's filter against the real API, on a phone: chosen in the sheet, held by the URL,
// survived by a reload, and never broken by a link's bad tags.

const say = copy("pt-PT");
const MYTH = "Mitologia grega";
const HEALED = "Cicatrizada";
const FRESH = "Fresca";
/** Values of this spec's own: forty characters with spaces and without, and one no Tipo goes with. */
const LONG_SPACED = "Linha fina com flores e ramos da galeria";
const LONG_SOLID = "Galeriapontilhismomandalasornamentalnova";
const LONG_TYPE = "Cicatrizadahamaisdeumanocomretoquefinais";
/** An archived value: a link that still carries it must open the page. */
const GONE = "Arquivada da galeria";

const POST_A = "Galeria A, fotografia um";
const A_HEALED = "Galeria A, cicatrizada";
const POST_B = "Galeria B";
const POST_C = "Galeria C";
const POST_D = "Galeria D";

test.describe.configure({ mode: "serial" });

const made: { owner?: BrowserContext; studio?: Studio; postA: string; postD: string; ids: Map<string, string> } = {
  postA: "",
  postD: "",
  ids: new Map(),
};

function idOf(name: string): string {
  const id = made.ids.get(name);
  if (id === undefined) {
    throw new Error(`the setup made no value ${name}`);
  }
  return id;
}

/** The address of the gallery filtered by the values named. */
function filtered(...names: string[]): string {
  return `/demo?${names.map((name) => `tag=${idOf(name)}`).join("&")}`;
}

async function archive(name: string): Promise<void> {
  const { studio } = made;
  const response = await studio?.request.post(`/api/styles/${idOf(name)}/archive`, { headers: studio.headers });
  expect(response?.ok(), `archive ${name}`).toBe(true);
}

/** Posts A (two photos, the second healed), B (fresh), C (no tags) and D (long names), through the API. */
async function makePosts(page: Page, studio: Studio): Promise<void> {
  const groups = await styleGroups(page.request);
  for (const value of groups.flatMap(({ values }) => values)) {
    made.ids.set(value.name, value.id);
  }
  for (const [group, name] of [
    ["Estilo", LONG_SPACED],
    ["Assunto", LONG_SOLID],
    ["Tipo", LONG_TYPE],
    ["Estilo", GONE],
  ] as const) {
    // oxlint-disable-next-line no-await-in-loop -- one value at a time, as the console adds them
    made.ids.set(name, await ownValue(studio, group, name));
  }
  await archive(GONE);
  const photo = (hue: number, label: string): Promise<Buffer> => landscapeJpeg(page, hue, label);
  made.postA = await publishPost(studio, {
    title: "Galeria A",
    caption: "",
    styleIds: [idOf(MYTH)],
    images: [
      { jpeg: await photo(20, "A1"), alt: POST_A },
      { jpeg: await photo(80, "A2"), alt: A_HEALED, photoStyleId: idOf(HEALED) },
    ],
  });
  await publishPost(studio, {
    title: POST_B,
    caption: "",
    styleIds: [idOf(MYTH)],
    images: [{ jpeg: await photo(140, "B"), alt: POST_B, photoStyleId: idOf(FRESH) }],
  });
  await publishPost(studio, { title: POST_C, caption: "", images: [{ jpeg: await photo(200, "C"), alt: POST_C }] });
  made.postD = await publishPost(studio, {
    title: POST_D,
    caption: "",
    styleIds: [idOf(LONG_SPACED), idOf(LONG_SOLID)],
    images: [{ jpeg: await photo(260, "D"), alt: POST_D, photoStyleId: idOf(LONG_TYPE) }],
  });
}

/** Every one is at least the 44 px a finger needs. */
async function expectTall(controls: Locator[]): Promise<void> {
  for (const control of controls) {
    // oxlint-disable-next-line no-await-in-loop -- measured in turn
    const box = await control.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
  }
}

test.beforeAll(async ({ browser }, testInfo) => {
  testInfo.setTimeout(120_000);
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  made.studio = await signedInStudio(page.request);
  await deleteAllPosts(made.studio);
  await makePosts(page, made.studio);
  await page.close();
});

// The values go back to the archive, and the sign-in link spent here is given back.
test.afterAll(async () => {
  await Promise.all([LONG_SPACED, LONG_SOLID, LONG_TYPE].map((name) => archive(name)));
  await made.owner?.close();
  reseed();
});

test("a filter chosen in the sheet shows the matching post by its cover, and survives a reload", async ({ page }) => {
  await page.goto("/demo");
  await expect(tile(page, POST_A)).toBeVisible();
  await expect(tile(page, POST_B)).toBeVisible();

  await filterButton(page).click();
  const sheet = page.getByRole("dialog", { name: say("studio_gallery_filter_title") });
  await expect(sheet.getByRole("button", { name: MYTH, exact: true })).toBeVisible();
  expect(await seriousViolations(page), "axe on the filter sheet").toStrictEqual([]);
  await sheet.getByRole("button", { name: say("studio_gallery_filter_close") }).click();
  await expect(sheet).toHaveCount(0);
  await expect(filterButton(page)).toBeFocused();

  await choose(page, filterButton(page), [MYTH, HEALED]);
  await expect(filterButton(page, 2)).toBeFocused();

  const shows = async (): Promise<void> => {
    await expect(tile(page, A_HEALED)).toBeVisible();
    await expect(tile(page, POST_A)).toHaveCount(0);
    await expect(tile(page, POST_B)).toHaveCount(0);
    await expect(tile(page, POST_C)).toHaveCount(0);
    await expect(chip(page, MYTH)).toBeVisible();
    await expect(chip(page, HEALED)).toBeVisible();
    expect(new URL(page.url()).searchParams.getAll("tag")).toStrictEqual([idOf(MYTH), idOf(HEALED)]);
  };
  await shows();
  await expect(page.getByRole("status")).toHaveText(say("studio_gallery_shown", { count: "1" }));
  expect(await seriousViolations(page), "axe on the filtered gallery").toStrictEqual([]);
  await page.reload();
  await shows();

  await chip(page, HEALED).click();
  await expect(tile(page, POST_B)).toBeVisible();
  await expect(tile(page, POST_A)).toBeVisible();
  await expect(filterButton(page, 1)).toBeFocused();
  await page.goBack();
  await shows();

  await page.getByRole("button", { name: say("studio_gallery_clear"), exact: true }).click();
  await expect(tile(page, POST_C)).toBeVisible();
  await expect(filterButton(page)).toBeFocused();
  await expect(page).toHaveURL("/demo");
});

test("a link with an archived, unknown or malformed tag still opens the gallery", async ({ page }) => {
  await page.goto(`${filtered(GONE)}&tag=00000000-0000-4000-8000-000000000000&tag=nonsense&sort=popular&cursor=stale`);

  for (const name of [POST_A, POST_B, POST_C]) {
    // oxlint-disable-next-line no-await-in-loop -- the same page, read in turn
    await expect(tile(page, name)).toBeVisible();
  }
  await expect(filterButton(page)).toBeVisible();
  await expect(page.getByRole("button", { name: say("studio_gallery_clear"), exact: true })).toHaveCount(0);
});

test("a combination nothing matches says so, and 'Limpar filtros' brings the gallery back", async ({ page }) => {
  await page.goto(filtered(LONG_SOLID, HEALED));

  await expect(page.getByRole("status")).toHaveText(say("studio_gallery_empty"));
  await expect(page.getByRole("status")).toBeVisible();
  await expect(tile(page, POST_A)).toHaveCount(0);
  expect(await seriousViolations(page), "axe on the empty gallery").toStrictEqual([]);

  await page.getByRole("button", { name: say("studio_gallery_clear_filters") }).click();
  for (const name of [POST_A, POST_B, POST_C, POST_D]) {
    // oxlint-disable-next-line no-await-in-loop -- the same page, read in turn
    await expect(tile(page, name)).toBeVisible();
  }
  await expect(filterButton(page)).toBeFocused();
});

test("a filtered page that fails is said, keeps what was shown, and can be tried again", async ({ page }) => {
  await page.goto("/demo");
  await expect(tile(page, POST_C)).toBeVisible();
  const failing = /\/api\/public\/studios\/demo\/posts\?.*tag=/u;
  await page.route(failing, (route) => route.fulfill({ status: 500, json: { code: "internal", message: "x" } }));

  await choose(page, filterButton(page), [MYTH]);
  await expect(page.getByRole("alert")).toHaveText(say("studio_gallery_filter_failed"));
  await expect(tile(page, POST_C)).toBeVisible();

  await page.unroute(failing);
  await page.getByRole("button", { name: say("common_retry") }).click();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(tile(page, POST_C)).toHaveCount(0);
});

test("a filter change with no network keeps the page, and can be tried again once back", async ({ context, page }) => {
  // Straight to the filtered address: the one the chip leads to has then never been loaded.
  await page.goto(filtered(MYTH));
  await expect(tile(page, POST_B)).toBeVisible();
  const studio = page.getByRole("heading", { level: 1 });

  await context.setOffline(true);
  await chip(page, MYTH).click();
  await expect(page.getByRole("alert")).toHaveText(say("studio_gallery_filter_failed"));
  await expect(studio).toBeVisible();
  await expect(tile(page, POST_B)).toBeVisible();

  await context.setOffline(false);
  await page.getByRole("button", { name: say("common_retry") }).click();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(tile(page, POST_C)).toBeVisible();
  await expect(filterButton(page)).toBeFocused();
});

test("a filter sheet that does not arrive is said, and arrives on the next press", async ({ page }) => {
  await page.goto("/demo");
  await expect(tile(page, POST_C)).toBeVisible();
  const chunk = /\/FilterSheet[^/]*\.(?:tsx|js)(?:\?.*)?$/u;
  await page.route(chunk, (route) => route.abort());

  await filterButton(page).click();
  await expect(page.getByRole("alert")).toHaveText(say("studio_gallery_tags_failed"));
  await expect(tile(page, POST_C)).toBeVisible();

  await page.unroute(chunk);
  await filterButton(page).click();
  await expect(page.getByRole("dialog", { name: say("studio_gallery_filter_title") })).toBeVisible();
});

test("a post's tags lead to the filtered gallery, and a photo's Tipo is shown", async ({ page }) => {
  await page.goto(`/demo/p/${made.postA}`);

  await expect(page.locator("main").getByText(HEALED, { exact: true })).toBeVisible();
  const link = page.getByRole("list", { name: say("post_styles_public") }).getByRole("link", { name: MYTH });
  await expectTall([link]);
  expect(await seriousViolations(page), "axe on a tagged post").toStrictEqual([]);

  await link.click();
  await expect(page).toHaveURL(filtered(MYTH));
  await expect(tile(page, POST_B)).toBeVisible();
  await expect(tile(page, POST_C)).toHaveCount(0);
});

/** How far the page scrolls sideways, and the controls and labels reaching past the screen's right edge. */
function sideways(page: Page): Promise<{ scroll: number; past: string[] }> {
  return page.evaluate(() => {
    const width = document.documentElement.clientWidth;
    const elements = [...document.querySelectorAll("button, main a, main span[data-slot='badge']")];
    return {
      scroll: document.documentElement.scrollWidth - width,
      past: elements.filter((each) => each.getBoundingClientRect().right > width).map((each) => each.textContent ?? ""),
    };
  });
}

test("forty-character names wrap inside 390 px in the chips, the sheet and the post", async ({ page }) => {
  const fits = { scroll: 0, past: [] };
  await page.goto(filtered(LONG_SPACED, LONG_SOLID, LONG_TYPE));
  await expect(tile(page, POST_D)).toBeVisible();
  await expectTall([filterButton(page, 3), chip(page, LONG_SPACED), chip(page, LONG_SOLID), chip(page, LONG_TYPE)]);
  expect(await sideways(page), "the chips").toStrictEqual(fits);

  await filterButton(page, 3).click();
  const sheet = page.getByRole("dialog", { name: say("studio_gallery_filter_title") });
  const toggles = [LONG_SPACED, LONG_SOLID, LONG_TYPE].map((name) => sheet.getByRole("button", { name, exact: true }));
  await expect(sheet.getByRole("button", { name: LONG_TYPE, exact: true })).toHaveAttribute("aria-pressed", "true");
  await expectTall(toggles);
  expect(await sideways(page), "the sheet").toStrictEqual(fits);

  await page.goto(`/demo/p/${made.postD}`);
  await expect(page.locator("main").getByText(LONG_TYPE, { exact: true })).toBeVisible();
  expect(await sideways(page), "the post").toStrictEqual(fits);
});
