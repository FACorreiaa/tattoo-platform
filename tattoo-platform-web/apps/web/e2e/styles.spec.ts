import type { APIRequestContext } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { copy, signIn } from "./support.ts";

// The styles screen and the client page's interest and personal link (Phase 2d, Task 11a). Read-only:
// the seed never deletes a style, so nothing is added here. One owner sign-in for the file, with a
// reseed on each side: it sorts late in the run, when the owner's five links an hour may be spent, and
// the specs after it sign the owner in too.

const say = copy("pt-PT");

test.beforeAll(reseed);
test.afterAll(reseed);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** Any client of the signed-in studio: the first one `GET /clients` lists. */
async function anyClientId(request: APIRequestContext): Promise<string> {
  const response = await request.get("/api/clients");
  const body: unknown = await response.json();
  const items: unknown[] = isRecord(body) && Array.isArray(body["items"]) ? body["items"] : [];
  const [first] = items;
  const id = isRecord(first) ? first["id"] : undefined;
  if (typeof id !== "string") {
    throw new TypeError("the demo studio has no client");
  }
  return id;
}

test("the owner sees the studio's styles with their controls, and the client page offers a personal link", async ({
  page,
}) => {
  await signIn(page, say);
  await page.goto("/app/styles");

  await expect(page.getByRole("heading", { level: 1, name: say("styles_title") })).toBeVisible();
  const rows = page.getByRole("list", { name: say("styles_list_label") }).getByRole("listitem");
  await expect(rows.first()).toBeVisible();
  await expect(page.getByLabel(say("styles_add_label"))).toBeVisible();
  // The first style cannot go up: its arrow is there, disabled.
  await expect(rows.first().getByRole("button").first()).toBeDisabled();
  expect(await seriousViolations(page), "axe on /app/styles").toStrictEqual([]);

  await page.goto(`/app/clients/${await anyClientId(page.request)}`);

  await expect(page.getByRole("heading", { level: 2, name: say("client_insights_title") })).toBeVisible();
  await expect(page.getByRole("heading", { level: 3, name: say("client_styles_title") })).toBeVisible();
  await expect(page.getByRole("button", { name: say("client_link_copy") })).toBeVisible();
  await expect(page.getByRole("button", { name: say("client_link_revoke") })).toBeVisible();
  expect(await seriousViolations(page), "axe on the client page").toStrictEqual([]);
});
