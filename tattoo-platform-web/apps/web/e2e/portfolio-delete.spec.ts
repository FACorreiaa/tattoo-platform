import type { BrowserContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Studio } from "./fixtures/images.ts";
import { deleteAllPosts, landscapeJpeg, publishPost, signedInStudio, uploadImage } from "./fixtures/images.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// Deleting a post from the console's editor, behind a confirm: a draft leaves the list, a published post
// leaves the studio's page. One owner sign-in for the file.

const say = copy("pt-PT");
/** Unique per run, so a post from an earlier run never satisfies an assertion. */
const RUN = Date.now().toString(36);
const KEPT = `Fica ${RUN}`;

test.describe.configure({ mode: "serial" });

const made: { owner?: BrowserContext; studio?: Studio } = {};

function ownerPage(): Promise<Page> {
  if (made.owner === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return made.owner.newPage();
}

function ownerStudio(): Studio {
  if (made.studio === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return made.studio;
}

/** Creates a draft titled `title` with one generated image. Returns its id. */
async function createDraft(page: Page, title: string): Promise<string> {
  const studio = ownerStudio();
  const mediaId = await uploadImage(studio, "post", await landscapeJpeg(page, 200, "D"));
  const response = await studio.request.post("/api/posts", {
    headers: studio.headers,
    data: { title, caption: "", media: [{ mediaId }], publish: false },
  });
  expect(response.ok(), "POST /posts (draft)").toBe(true);
  const created: unknown = await response.json();
  const id: unknown = typeof created === "object" && created !== null ? Reflect.get(created, "id") : undefined;
  if (typeof id !== "string") {
    throw new TypeError("POST /posts answered without an id");
  }
  return id;
}

/** Deletes the post open in the editor, through its confirm dialog, and lands back on the list. */
async function deleteFromEditor(page: Page): Promise<void> {
  await page.getByRole("button", { name: say("post_delete") }).click();
  const dialog = page.getByRole("dialog", { name: say("post_delete_title") });
  await expect(dialog).toBeVisible();
  expect(await seriousViolations(page), "axe on the delete dialog").toStrictEqual([]);
  await dialog.getByRole("button", { name: say("post_delete_confirm") }).click();
  await expect(page).toHaveURL("/app/portfolio");
}

test.beforeAll(async ({ browser }, testInfo) => {
  testInfo.setTimeout(120_000);
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  made.studio = await signedInStudio(page.request);
  await deleteAllPosts(made.studio);
  // A post that stays, so the list is not empty after a delete.
  await createDraft(page, KEPT);
  await page.close();
});

test.afterAll(async () => {
  if (made.studio !== undefined) {
    await deleteAllPosts(made.studio);
  }
  await made.owner?.close();
});

test("a draft deleted from the editor, after a confirm, is gone from the list", async () => {
  const page = await ownerPage();
  const title = `Apagar rascunho ${RUN}`;
  const id = await createDraft(page, title);

  await page.goto("/app/portfolio");
  await expect(page.getByRole("link", { name: new RegExp(title, "u") })).toHaveCount(1);
  await page.goto(`/app/portfolio/${id}`);
  // Cancelling deletes nothing.
  await page.getByRole("button", { name: say("post_delete") }).click();
  await page.getByRole("button", { name: say("common_cancel") }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page).toHaveURL(`/app/portfolio/${id}`);

  await deleteFromEditor(page);
  await expect(page.getByRole("link", { name: new RegExp(KEPT, "u") })).toHaveCount(1);
  await expect(page.getByRole("link", { name: new RegExp(title, "u") })).toHaveCount(0);
  await page.close();
});

test("a published post deleted from the editor is gone from the studio's page", async () => {
  const page = await ownerPage();
  const title = `Apagar publicada ${RUN}`;
  const alt = `Andorinha a apagar ${RUN}`;
  const jpeg = await landscapeJpeg(page, 260, "P");
  const id = await publishPost(ownerStudio(), { title, caption: "", images: [{ jpeg, alt }] });

  const publicPage = await ownerPage();
  await publicPage.goto("/demo");
  await expect(publicPage.getByRole("link", { name: alt })).toHaveCount(1);

  await page.goto(`/app/portfolio/${id}`);
  await deleteFromEditor(page);

  await publicPage.goto("/demo");
  await expect(publicPage.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(publicPage.getByRole("link", { name: alt })).toHaveCount(0);
  await publicPage.goto(`/demo/p/${id}`);
  await expect(publicPage.getByRole("heading", { level: 1 })).toHaveText(say("post_not_found_title"));
  await publicPage.close();
  await page.close();
});
