import type { Browser, BrowserContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Studio } from "./fixtures/images.ts";
import { coverJpeg, deleteAllPosts, landscapeJpeg, setProfile, signedInStudio } from "./fixtures/images.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, signIn, switcher, switchStudio } from "./support.ts";

// Portfolio posts and the studio profile, made in the console as a person would: files picked in the
// browser, uploaded with progress, processed by the variants job, then seen on the public page. One
// owner sign-in and one guest sign-in for the file, each kept in its own context.

const say = copy("pt-PT");
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";
const GUEST = "guest@estudio.test";
const DESKTOP = { width: 1280, height: 800 };
/** Unique per run, so a post or link from an earlier run never satisfies an assertion. */
const RUN = Date.now().toString(36);
const TITLE = `Rosa fina ${RUN}`;
const FIRST_ALT = `Rosa no pulso, de perto ${RUN}`;
/** `GET /media/{id}`, not a variant (`/media/{id}/400.jpg`). */
const MEDIA_STATE = /\/api\/media\/[0-9a-f-]{36}$/u;
/** A variant on the console's media path (`/api/media/{id}/400.jpg`), not the public one. */
const CONSOLE_MEDIA = /^\/api\/media\/[0-9a-f-]{36}\//u;

test.describe.configure({ mode: "serial" });

const made: { owner?: BrowserContext; studio?: Studio; postUrl: string } = { postUrl: "" };

function ownerPage(): Promise<Page> {
  if (made.owner === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return made.owner.newPage();
}

/** The owner on a desktop: a mouse, no touch, 1×, signed in with the phone context's session (no new link). */
async function ownerDesktop(browser: Browser): Promise<BrowserContext> {
  if (made.owner === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return browser.newContext({
    viewport: DESKTOP,
    isMobile: false,
    hasTouch: false,
    deviceScaleFactor: 1,
    locale: "pt-PT",
    colorScheme: "dark",
    storageState: await made.owner.storageState(),
  });
}

/** Three generated JPEGs, told apart by hue and label, as the file picker hands them over. */
async function threeFiles(page: Page): Promise<{ name: string; mimeType: string; buffer: Buffer }[]> {
  const files = [];
  for (const [index, label] of ["A", "B", "C"].entries()) {
    // oxlint-disable-next-line no-await-in-loop -- one canvas, drawn in turn
    const buffer = await landscapeJpeg(page, 40 + index * 110, label);
    files.push({ name: `${label}.jpg`, mimeType: "image/jpeg", buffer });
  }
  return files;
}

/** The editor's image list: one row per image, in order. */
function imageRows(page: Page): ReturnType<Page["getByRole"]> {
  return page.getByRole("list", { name: say("post_images_title") }).getByRole("listitem");
}

test.beforeAll(async ({ browser }, testInfo) => {
  testInfo.setTimeout(120_000);
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  made.studio = await signedInStudio(page.request);
  await deleteAllPosts(made.studio);
  await setProfile(made.studio, { bio: "", links: [] });
  await page.close();
});

test.afterAll(async () => {
  await made.owner?.close();
  // The owner and the guest each spent a sign-in link: the next specs start with the full allowance.
  reseed();
});

test("an empty portfolio says so in one sentence, with one button", async () => {
  const page = await ownerPage();
  await page.goto("/app/portfolio");

  await expect(page.getByText(say("portfolio_empty"))).toBeVisible();
  await expect(page.getByRole("link", { name: say("portfolio_new") })).toHaveCount(1);
  expect(await seriousViolations(page), "axe on the empty portfolio").toStrictEqual([]);
  await page.close();
});

test("a draft with three images: Publicar waits while one processes, and the draft reopens with its thumbnails", async () => {
  test.setTimeout(90_000);
  const page = await ownerPage();
  // The third image stays processing until released, whatever the variants job has done.
  const held = { media: "", release: false };
  await page.route(MEDIA_STATE, async (route) => {
    const response = await route.fetch();
    const body: unknown = await response.json();
    const media = typeof body === "object" && body !== null ? body : {};
    const id = route.request().url().split("/").pop() ?? "";
    const holding = !held.release && held.media === id;
    await route.fulfill({ response, json: holding ? { ...media, state: "processing", sources: [] } : media });
  });
  page.on("request", (request) => {
    if (held.media === "" && request.method() === "POST" && request.url().endsWith("/complete")) {
      held.media = request.url().split("/").at(-2) ?? "";
    }
  });

  await page.goto("/app/portfolio/new");
  const files = await threeFiles(page);
  // One at a time, so the first upload to complete is the held one: it becomes image 1.
  await page.getByLabel(say("post_images_add")).setInputFiles(files.slice(0, 1));
  await expect(page.getByText(say("media_processing"))).toBeVisible();
  await page.getByLabel(say("post_images_add")).setInputFiles(files.slice(1));
  await expect(imageRows(page)).toHaveCount(3);
  await expect(page.getByText(say("media_processing"))).toHaveCount(1);
  await expect(page.getByRole("button", { name: say("post_publish") })).toBeDisabled();
  expect(await seriousViolations(page), "axe on the editor").toStrictEqual([]);

  await page.getByLabel(say("post_title_label")).fill(TITLE);
  await page.getByRole("button", { name: say("post_save_draft") }).click();
  await expect(page.getByText(say("post_saved"))).toBeVisible();
  await expect(page).toHaveURL(/\/app\/portfolio\/[0-9a-f-]{36}$/u);
  made.postUrl = new URL(page.url()).pathname;

  held.release = true;
  await page.goto("/app/portfolio");
  await page.getByRole("link", { name: new RegExp(TITLE, "u") }).click();
  await expect(page).toHaveURL(made.postUrl);
  await expect(imageRows(page)).toHaveCount(3);
  // Three thumbnails, each from the console's own media path, not the public one and not a stand-in.
  await expect(imageRows(page).locator("img")).toHaveCount(3);
  for (const image of await imageRows(page).locator("img").all()) {
    // oxlint-disable-next-line no-await-in-loop -- each thumbnail, in order
    await expect(image).toHaveAttribute("src", CONSOLE_MEDIA);
    // oxlint-disable-next-line no-await-in-loop -- each thumbnail, in order
    await expect(image).toHaveJSProperty("complete", true);
    // oxlint-disable-next-line no-await-in-loop -- each thumbnail, in order
    expect(await image.evaluate((element: HTMLImageElement) => element.naturalWidth)).toBeGreaterThan(0);
  }
  await page.close();
});

test("reordered and described, the post publishes first on the studio page, and unpublishing takes it off", async () => {
  test.setTimeout(90_000);
  const page = await ownerPage();
  await page.goto(made.postUrl);
  await expect(page.getByRole("button", { name: say("post_publish") })).toBeEnabled();
  const sourceOf = (row: number): Promise<string | null> => imageRows(page).nth(row).locator("img").getAttribute("src");
  const third = await sourceOf(2);

  // Image 3 moves to the front in two presses. Focus follows it: its "earlier" button, then, once it is
  // first and "earlier" is disabled, its "later" button.
  const earlier = (number: string): ReturnType<Page["getByRole"]> =>
    page.getByRole("button", { name: say("post_image_earlier_named", { number }) });
  await earlier("3").click();
  await expect(earlier("2")).toBeFocused();
  await earlier("2").click();
  await expect(page.getByRole("button", { name: say("post_image_later_named", { number: "1" }) })).toBeFocused();
  expect(await sourceOf(0)).toBe(third);
  await page.getByLabel(say("post_image_alt_label", { number: "1" })).fill(FIRST_ALT);
  await page.getByRole("button", { name: say("post_publish") }).click();
  await expect(page.getByText(say("post_published_note"))).toBeVisible();

  const publicPage = await ownerPage();
  await publicPage.goto("/demo");
  const tiles = publicPage.getByRole("region", { name: say("studio_gallery_title") }).getByRole("link");
  await expect(tiles.first()).toHaveAccessibleName(FIRST_ALT);
  await tiles.first().click();
  await expect(publicPage.getByRole("heading", { level: 1 })).toHaveText(TITLE);
  await expect(publicPage.locator("main img")).toHaveCount(3);
  expect(await publicPage.locator("main img").first().getAttribute("alt")).toBe(FIRST_ALT);

  await page.getByRole("button", { name: say("post_unpublish") }).click();
  await expect(page.getByText(say("post_unpublished_note"))).toBeVisible();
  await publicPage.goto("/demo");
  await expect(publicPage.getByRole("link", { name: FIRST_ALT })).toHaveCount(0);
  await publicPage.close();
  await page.close();
});

test("on a desktop, the list shows the post's row with its state, and the editor offers Publicar again", async ({
  browser,
}) => {
  const desktop = await ownerDesktop(browser);
  const page = await desktop.newPage();
  await page.goto("/app/portfolio");

  const row = page.getByRole("link", { name: new RegExp(TITLE, "u") });
  await expect(row).toContainText(say("post_state_unpublished"));
  await expect(row.locator("img")).toHaveJSProperty("complete", true);
  await expect(page.getByRole("link", { name: say("portfolio_new") })).toHaveCount(1);
  expect(await seriousViolations(page), "axe on the portfolio list").toStrictEqual([]);

  await row.click();
  await expect(imageRows(page)).toHaveCount(3);
  await expect(page.getByLabel(say("post_image_alt_label", { number: "1" }))).toHaveValue(FIRST_ALT);
  await expect(page.getByRole("button", { name: say("post_publish") })).toBeEnabled();
  expect(await seriousViolations(page), "axe on the editor, desktop").toStrictEqual([]);
  await desktop.close();
});

test("on a desktop, the studio's bio, an Instagram link and a cover set in /app/studio show on its page", async ({
  browser,
}) => {
  test.setTimeout(90_000);
  const desktop = await ownerDesktop(browser);
  const page = await desktop.newPage();
  const handle = `tinta.${RUN}`;
  await page.goto("/app/studio");

  await page.getByLabel(say("profile_cover_add")).setInputFiles({
    name: "capa.jpg",
    mimeType: "image/jpeg",
    buffer: await coverJpeg(page),
  });
  await page.getByLabel(say("profile_bio_label")).fill(`Linha fina em Lisboa ${RUN}.`);
  await page.getByRole("button", { name: say("profile_link_add") }).click();
  await page.getByLabel(say("profile_link_value_label", { number: "1" }), { exact: true }).fill(handle);
  const save = page.getByRole("button", { name: say("profile_save"), exact: true });
  await expect(save).toBeEnabled({ timeout: 20_000 });
  await save.click();
  await expect(page.getByText(say("profile_saved"))).toBeVisible();
  expect(await seriousViolations(page), "axe on /app/studio").toStrictEqual([]);

  await page.getByRole("link", { name: say("profile_view_page") }).click();
  await expect(page).toHaveURL("/demo");
  await expect(page.getByText(`Linha fina em Lisboa ${RUN}.`)).toBeVisible();
  await expect(page.getByRole("main").getByRole("link", { name: `Instagram @${handle}` })).toBeVisible();
  await expect(page.locator("img").first()).toHaveAttribute("src", /\/api\/public\/media\/demo\//u);
  await desktop.close();
});

test("a guest during their spot writes a post; the credit starts empty, and it waits in the list as a draft", async ({
  browser,
}, testInfo) => {
  test.setTimeout(90_000);
  const guest = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await guest.newPage();
  await signIn(page, say, GUEST);
  await page.waitForURL("**/app");
  await expect(switcher(page, say, DEMO_STUDIO).or(switcher(page, say, GUEST_STUDIO))).toBeVisible();
  if (await switcher(page, say, GUEST_STUDIO).isVisible()) {
    await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
  }

  await page.goto("/app/portfolio/new");
  await expect(page.getByLabel(say("post_credit_label"))).toHaveValue("");
  const [file] = await threeFiles(page);
  await page.getByLabel(say("post_images_add")).setInputFiles(file ?? []);
  await page.getByLabel(say("post_title_label")).fill(`Convidado ${RUN}`);
  const draft = page.getByRole("button", { name: say("post_save_draft") });
  await expect(draft).toBeEnabled({ timeout: 20_000 });
  // A guest's post shows the guest's credit, so Publicar waits for one (ruling 9 with P1).
  await expect(page.getByRole("button", { name: say("post_publish") })).toBeDisabled();
  await expect(page.getByText(say("post_credit_required"))).toBeVisible();
  await draft.click();
  await expect(page.getByText(say("post_saved"))).toBeVisible();

  await page.goto("/app/portfolio");
  const row = page.getByRole("link", { name: new RegExp(`Convidado ${RUN}`, "u") });
  await expect(row).toContainText(say("post_state_draft"));

  // The studio's profile is the owner's: a guest is told so, and sees no form.
  await page.goto("/app/studio");
  await expect(page.getByRole("heading", { name: say("profile_owner_only_title") })).toBeVisible();
  await expect(page.getByLabel(say("profile_bio_label"))).toHaveCount(0);
  await guest.close();
});
