import { randomUUID } from "node:crypto";

import type { APIRequestContext } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import type { Studio } from "./fixtures/images.ts";
import { landscapeJpeg, publishPost, signedInStudio } from "./fixtures/images.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, signIn } from "./support.ts";

// The personal link, end to end (Phase 2d): the owner copies a client's link from the client page, the
// client follows it on their own phone, accepts to share what they view and opens a post, and the
// owner's client page then names that post's style under "Estilos que vê". That list is read live from
// the signals; the engagement badge beside it is only worked out at night, so it is not asserted.
// The plain seed has no posts and tags none, and its ten clients with signals have answered the notice
// already, so the spec makes its own: a post tagged with one of the studio's styles, and a client nobody
// has asked. The post is deleted at the end; the reseed clears the signals and the sign-in links.

const say = copy("pt-PT");
const STUDIO_NAME = "Estúdio Tinta Demo";
const POST_HUE = 210;

test.beforeAll(reseed);
test.afterAll(reseed);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** The first active style of the signed-in studio, as `GET /styles` orders them. */
async function firstStyle(request: APIRequestContext): Promise<{ id: string; name: string }> {
  const response = await request.get("/api/styles");
  const body: unknown = await response.json();
  const items: unknown[] = isRecord(body) && Array.isArray(body["items"]) ? body["items"] : [];
  const [first] = items;
  if (!isRecord(first) || typeof first["id"] !== "string" || typeof first["name"] !== "string") {
    throw new TypeError("the demo studio has no style");
  }
  return { id: first["id"], name: first["name"] };
}

/** A new client of the signed-in studio, whom nobody has asked about insights. Returns its id. */
async function createClient(studio: Studio, name: string): Promise<string> {
  const response = await studio.request.post("/api/clients", { headers: studio.headers, data: { name } });
  const body: unknown = await response.json().catch(() => undefined);
  if (!response.ok() || !isRecord(body) || typeof body["id"] !== "string") {
    throw new Error(`POST /clients answered ${response.status()}: ${JSON.stringify(body)}`);
  }
  return body["id"];
}

/** The names of the styles the client has viewed, from `GET /clients/{id}/insights`. */
async function viewedStyles(request: APIRequestContext, clientId: string): Promise<unknown[]> {
  const response = await request.get(`/api/clients/${clientId}/insights`);
  const body: unknown = await response.json();
  const styles: unknown[] = isRecord(body) && Array.isArray(body["styles"]) ? body["styles"] : [];
  return styles.map((style) => (isRecord(style) ? style["name"] : undefined));
}

test("a client follows their personal link, accepts, views a tagged post, and their page shows the style", async ({
  browser,
  page,
}, testInfo) => {
  const tag = randomUUID().slice(0, 8);
  await signIn(page, say);
  await page.waitForURL("**/app");
  const studio = await signedInStudio(page.request);
  const style = await firstStyle(page.request);
  const postId = await publishPost(studio, {
    title: `Trabalho ${tag}`,
    caption: `Feito para o teste do link pessoal (${tag}).`,
    styleIds: [style.id],
    images: [{ jpeg: await landscapeJpeg(page, POST_HUE, tag), alt: `Trabalho ${tag}` }],
  });
  try {
    const clientId = await createClient(studio, `Visitante E2E ${tag}`);

    // The owner: the client has viewed nothing yet; copy their personal link.
    await page.goto(`/app/clients/${clientId}`);
    await expect(page.getByText(say("client_styles_empty"))).toBeVisible();
    await page.getByRole("button", { name: say("client_link_copy") }).click();
    const link = await page.getByRole("textbox", { name: say("client_link_field") }).inputValue();
    const linkPath = new URL(link).pathname;
    expect(linkPath).toMatch(/^\/c\/[\w-]+$/u);

    // The client, on their own phone with no session: the link leads to the studio's page, which asks.
    const phone = await browser.newContext(contextOptions(testInfo.project.use));
    try {
      const visitor = await phone.newPage();
      await visitor.goto(linkPath);
      await visitor.waitForURL("**/demo");
      const notice = visitor.getByText(say("visitor_notice_title", { studio: STUDIO_NAME }));
      await expect(notice).toBeVisible();
      expect(await seriousViolations(visitor), "axe on the consent notice").toStrictEqual([]);
      await visitor.getByRole("button", { name: say("visitor_notice_accept") }).click();
      await expect(notice).toHaveCount(0);
      await expect(visitor.getByRole("button", { name: say("visitor_withdraw") })).toBeVisible();

      // They open the tagged post: its view is theirs now.
      await visitor.goto(`/demo/p/${postId}`);
      await expect(visitor.getByRole("heading", { level: 1, name: `Trabalho ${tag}` })).toBeVisible();
      // The view is a beacon with no answer to wait for: ask the API until it has counted it.
      await expect
        .poll(() => viewedStyles(page.request, clientId), { timeout: 10_000, intervals: [250, 500, 1000] })
        .toContain(style.name);
    } finally {
      await phone.close();
    }

    // The owner again: the client's page names the style they viewed.
    await page.reload();
    const interest = page.getByRole("list", { name: say("client_styles_title") });
    await expect(interest.getByRole("listitem").filter({ hasText: style.name })).toBeVisible();
    await expect(page.getByText(say("client_insights_consent_granted"))).toBeVisible();
    await expect(page.getByText(say("client_styles_empty"))).toHaveCount(0);
  } finally {
    const removed = await studio.request.delete(`/api/posts/${postId}`, { headers: studio.headers });
    expect(removed.ok(), `DELETE /posts/${postId} answered ${removed.status()}`).toBe(true);
  }
});
