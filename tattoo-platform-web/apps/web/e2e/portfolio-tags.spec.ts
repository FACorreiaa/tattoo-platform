import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { deleteAllPosts, landscapeJpeg, signedInStudio, uploadImage } from "./fixtures/images.ts";
import { ownValue, styleGroups } from "./fixtures/tags.ts";
import { reseed } from "./global-setup.ts";
import { copy, signIn, switcher, switchStudio } from "./support.ts";

// The post editor's tags (one picker per group) and each photo's Tipo, against the real API: an owner's
// post keeps them through a reload, an archived tag stays until removed, and a guest has the pickers too.

const say = copy("pt-PT");
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";
/** A value of this spec's own, archived once the post has it. */
const RETIRED = "Só dos testes";

test.describe.configure({ mode: "serial" });

// The owner and the guest each spend a sign-in link: the next specs start with the full allowance.
test.afterAll(reseed);

function toggle(page: Page, group: string, name: string): ReturnType<Page["getByRole"]> {
  return page.getByRole("toolbar", { name: group, exact: true }).getByRole("button", { name, exact: true });
}

function type(page: Page, number: string): ReturnType<Page["getByRole"]> {
  return page.getByRole("combobox", { name: say("post_image_type_label", { number }) });
}

async function saveDraft(page: Page): Promise<void> {
  await page.getByRole("button", { name: say("post_save_draft") }).click();
  await expect(page.getByText(say("post_saved"))).toBeVisible();
}

/** A draft with two photos and no tags, made through the API. Returns its address in the console. */
async function twoPhotoDraft(page: Page): Promise<{ address: string; archive: () => Promise<void> }> {
  const studio = await signedInStudio(page.request);
  await deleteAllPosts(studio);
  const retired = await ownValue(studio, "Estilo", RETIRED);
  const media = [];
  for (const [index, label] of ["A", "B"].entries()) {
    // oxlint-disable-next-line no-await-in-loop -- one canvas, drawn in turn
    const jpeg = await landscapeJpeg(page, 40 + index * 110, label);
    // oxlint-disable-next-line no-await-in-loop -- the media queue works one image at a time
    media.push({ mediaId: await uploadImage(studio, "post", jpeg) });
  }
  const response = await page.request.post("/api/posts", {
    headers: studio.headers,
    data: { title: "Etiquetas", caption: "", credit: "Rita", media, publish: false },
  });
  expect(response.ok(), "POST /posts").toBe(true);
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the API's own documented answer
  const created = (await response.json()) as { id: string };
  const archive = async (): Promise<void> => {
    const archived = await page.request.post(`/api/styles/${retired}/archive`, { headers: studio.headers });
    expect(archived.ok(), "archive").toBe(true);
  };
  return { address: `/app/portfolio/${created.id}`, archive };
}

test("a post is tagged in two groups and a photo given a Tipo, kept on reload, an archived tag and all", async ({
  page,
}) => {
  test.setTimeout(90_000);
  await signIn(page, say);
  await page.waitForURL("**/app");
  const draft = await twoPhotoDraft(page);
  await page.goto(draft.address);

  await toggle(page, "Estilo", RETIRED).click();
  await toggle(page, "Assunto", "Animais").click();
  await type(page, "2").selectOption({ label: "Cicatrizada" });
  await saveDraft(page);

  await page.reload();
  await expect(toggle(page, "Estilo", RETIRED)).toHaveAttribute("aria-pressed", "true");
  await expect(toggle(page, "Assunto", "Animais")).toHaveAttribute("aria-pressed", "true");
  await expect(type(page, "2").locator("option:checked")).toHaveText("Cicatrizada");
  await expect(type(page, "1").locator("option:checked")).toHaveText(say("post_image_type_none"));

  // Archived since: said so on the post, kept by a save, and gone only once removed.
  await draft.archive();
  await page.reload();
  const badge = page.getByText(say("post_tags_archived", { name: RETIRED }));
  await expect(badge).toBeVisible();
  await saveDraft(page);
  await page.reload();
  await expect(badge).toBeVisible();
  expect(await seriousViolations(page), "axe on the editor with tags").toStrictEqual([]);

  const remove = page.getByRole("button", { name: say("post_tags_remove", { name: RETIRED }) });
  await remove.focus();
  await page.keyboard.press("Enter");
  await expect(badge).toHaveCount(0);
  await expect(page.getByText(say("post_tags_hint"))).toBeFocused();
  await saveDraft(page);
  await page.reload();
  await expect(toggle(page, "Assunto", "Animais")).toHaveAttribute("aria-pressed", "true");
  await expect(badge).toHaveCount(0);
});

test("a guest has the pickers, reads archived values and saves a tag and a Tipo", async ({ page }) => {
  test.setTimeout(90_000);
  await signIn(page, say, "guest@estudio.test");
  await page.waitForURL("**/app");
  await expect(switcher(page, say, DEMO_STUDIO).or(switcher(page, say, GUEST_STUDIO))).toBeVisible();
  if (await switcher(page, say, GUEST_STUDIO).isVisible()) {
    await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
  }

  const groups = await styleGroups(page.request);
  const retired = groups.flatMap(({ values }) => values).find(({ name }) => name === RETIRED);
  expect(retired?.archived).toBe(true);

  await page.goto("/app/portfolio/new");
  const file = { name: "A.jpg", mimeType: "image/jpeg", buffer: await landscapeJpeg(page, 200, "G") };
  await page.getByLabel(say("post_images_add")).setInputFiles(file);
  await toggle(page, "Assunto", "Animais").click();
  await type(page, "1").selectOption({ label: "Fresca" });
  await expect(page.getByRole("button", { name: say("post_save_draft") })).toBeEnabled({ timeout: 20_000 });
  await saveDraft(page);
  await page.reload();
  await expect(toggle(page, "Assunto", "Animais")).toHaveAttribute("aria-pressed", "true");
  await expect(type(page, "1").locator("option:checked")).toHaveText("Fresca");
});

/** Forty characters, the longest a value's name can be: with spaces to wrap at, and with none. */
const LONG_PICKABLE = ["Linha fina com flores e ramos selvagens ", "Neotradicionalornamentalgeometricofloral"];
const LONG_RETIRED = ["Realismo a preto e cinzento com detalhes", "Blackworkpontilhismomandalasagradaescura"];

/** The elements that reach past the screen's right edge, and how far the page scrolls sideways. */
function sideways(page: Page): Promise<{ scroll: number; past: string[] }> {
  return page.evaluate(() => {
    const width = document.documentElement.clientWidth;
    const elements = [...document.querySelectorAll("main button, main li > span, main select")];
    return {
      scroll: document.documentElement.scrollWidth - width,
      past: elements.filter((each) => each.getBoundingClientRect().right > width).map((each) => each.textContent ?? ""),
    };
  });
}

test("forty-character names wrap on a phone, as toggles, badges and remove buttons", async ({ page }) => {
  test.setTimeout(90_000);
  await signIn(page, say);
  await page.waitForURL("**/app");
  const draft = await twoPhotoDraft(page);
  const studio = await signedInStudio(page.request);
  const own = (name: string): Promise<string> => ownValue(studio, "Estilo", name.trim().padEnd(40, "s"));
  const pickable = [];
  const retired = [];
  for (const [index, name] of LONG_PICKABLE.entries()) {
    // oxlint-disable-next-line no-await-in-loop -- one value after another: each takes the next position
    pickable.push(await own(name));
    // oxlint-disable-next-line no-await-in-loop -- as above
    retired.push(await own(LONG_RETIRED[index] ?? ""));
  }
  const archive = async (ids: string[]): Promise<void> => {
    for (const id of ids) {
      // oxlint-disable-next-line no-await-in-loop -- a handful, in order
      const response = await page.request.post(`/api/styles/${id}/archive`, { headers: studio.headers });
      expect(response.ok(), "archive").toBe(true);
    }
  };
  const id = draft.address.split("/").pop() ?? "";
  const saved = await page.request.get(`/api/posts/${id}`);
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the API's own documented answer
  const post = (await saved.json()) as { title: string; caption: string; credit: string; media: { mediaId: string }[] };
  const tagged = await page.request.patch(`/api/posts/${id}`, {
    headers: studio.headers,
    data: {
      title: post.title,
      caption: post.caption,
      credit: post.credit,
      media: post.media.map(({ mediaId }) => ({ mediaId })),
      styleIds: retired,
    },
  });
  expect(tagged.ok(), "PATCH /posts/{id}").toBe(true);
  await archive(retired);

  await page.goto(draft.address);
  await expect(
    page.getByRole("button", { name: say("post_tags_remove", { name: LONG_RETIRED[0] ?? "" }) }),
  ).toBeVisible();
  expect(await sideways(page)).toStrictEqual({ scroll: 0, past: [] });
  await archive(pickable);
});
