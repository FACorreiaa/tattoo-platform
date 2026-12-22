import { randomUUID } from "node:crypto";

import type { APIRequestContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { copy, navLinks, signIn, switcher, switchStudio } from "./support.ts";

// The "Etiquetas" screen (gallery tags, Task 6) and the client page's interest and personal link (Phase
// 2d, Task 11a). The seed never deletes or resets a group or a value, so the test that changes them puts
// them back through the API, before and after: Romano into Assunto, and its own group and value archived
// under names no later run asks for. A reseed on each side: the file sorts late in the run, when the
// owner's five links an hour may be spent, and the specs after it sign the owner in too.

const say = copy("pt-PT");

const GROUP = "Animais marinhos";
const VALUE = "Polvo";
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";

test.beforeAll(reseed);
test.afterAll(reseed);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

interface Named {
  id: string;
  name: string;
}

interface Group extends Named {
  archived: boolean;
  values: Named[];
}

/** Undoes what the group test does, whether it finished or stopped half way. */
async function tidy(page: Page): Promise<void> {
  const session = await page.request.get("/api/me");
  const me: unknown = await session.json();
  const tenant = isRecord(me) ? me["activeTenantId"] : undefined;
  const response = await page.request.get("/api/style-groups?archived=true");
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the API's own documented answer
  const { items } = (await response.json()) as { items: Group[] };
  const headers = { "X-Tp-Tenant": String(tenant) };
  const write = async (method: "patch" | "post", path: string, data?: object): Promise<void> => {
    const answer = await page.request[method](`/api${path}`, data === undefined ? { headers } : { headers, data });
    expect(answer.ok(), `${method} ${path}`).toBe(true);
  };
  const subject = items.find(({ name }) => name === "Assunto");
  const values = items.flatMap(({ values: each }) => each);
  const roman = values.find(({ name }) => name === "Romano");
  if (subject !== undefined && roman !== undefined && !subject.values.some(({ id }) => id === roman.id)) {
    await write("patch", `/styles/${roman.id}`, { groupId: subject.id });
  }
  const suffix = randomUUID().slice(0, 8);
  const value = values.find(({ name }) => name === VALUE);
  if (value !== undefined) {
    await write("patch", `/styles/${value.id}`, { name: `${VALUE} ${suffix}` });
    await write("post", `/styles/${value.id}/archive`);
  }
  const group = items.find(({ name }) => name === GROUP);
  if (group !== undefined) {
    await write("patch", `/style-groups/${group.id}`, { name: `${GROUP} ${suffix}` });
    await write("post", `/style-groups/${group.id}/archive`);
  }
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

test("the owner sees the studio's groups with their controls, and the client page offers a personal link", async ({
  page,
}) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.goto("/app/styles");

  await expect(page.getByRole("heading", { level: 1, name: say("styles_title") })).toBeVisible();
  const style = page.getByRole("region", { name: "Estilo", exact: true });
  const rows = style.getByRole("list").getByRole("listitem");
  await expect(rows.first()).toBeVisible();
  await expect(style.getByLabel(say("styles_add_label"))).toBeVisible();
  // The first group and the first value cannot go up: their arrows are there, disabled.
  await expect(page.getByRole("button", { name: say("styles_group_up", { name: "Estilo" }) })).toBeDisabled();
  await expect(rows.first().getByRole("button").first()).toBeDisabled();
  const photo = page.getByRole("region", { name: "Tipo", exact: true });
  await expect(photo.getByText(say("styles_group_photo_hint"))).toBeVisible();
  await expect(photo.getByRole("button", { name: say("styles_group_archive") })).toHaveCount(0);
  await expect(photo.getByRole("combobox")).toHaveCount(0);
  expect(await seriousViolations(page), "axe on /app/styles").toStrictEqual([]);

  await page.goto(`/app/clients/${await anyClientId(page.request)}`);

  await expect(page.getByRole("heading", { level: 2, name: say("client_insights_title") })).toBeVisible();
  await expect(page.getByRole("heading", { level: 3, name: say("client_styles_title") })).toBeVisible();
  await expect(page.getByRole("button", { name: say("client_link_copy") })).toBeVisible();
  await expect(page.getByRole("button", { name: say("client_link_revoke") })).toBeVisible();
  expect(await seriousViolations(page), "axe on the client page").toStrictEqual([]);
});

test("the owner adds a group and a value, moves one in, and archives and restores the group", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await tidy(page);
  await page.goto("/app/styles");

  await page.getByLabel(say("styles_group_name_label")).fill(GROUP);
  await page.getByRole("button", { name: say("styles_group_add") }).click();
  const group = page.getByRole("region", { name: GROUP, exact: true });
  await group.getByLabel(say("styles_add_label")).fill(VALUE);
  await group.getByRole("button", { name: say("styles_add") }).click();
  await expect(group.getByText(VALUE, { exact: true })).toBeVisible();

  const roman = page
    .getByRole("region", { name: "Assunto", exact: true })
    .getByRole("listitem")
    .filter({ hasText: "Romano" });
  // As a person does: the select has focus when the group is picked (`selectOption` alone gives none).
  const move = roman.getByRole("combobox", { name: say("styles_move_to") });
  await move.focus();
  await move.selectOption({ label: GROUP });
  await expect(group.getByText("Romano", { exact: true })).toBeVisible();
  await expect(group.getByRole("button", { name: say("styles_rename", { name: "Romano" }) })).toBeFocused();
  expect(await seriousViolations(page), "axe with the new group").toStrictEqual([]);

  await group.getByRole("button", { name: say("styles_group_archive") }).click();
  const dialog = page.getByRole("dialog", { name: say("styles_group_archive") });
  await expect(dialog.getByText(say("styles_group_archive_body"))).toBeVisible();
  expect(await seriousViolations(page), "axe on the archive dialog").toStrictEqual([]);
  await dialog.getByRole("button", { name: say("styles_archive_confirm") }).click();
  await expect(group).toHaveCount(0);

  await page.getByRole("button", { name: say("styles_group_restore", { name: GROUP }), exact: true }).click();
  await expect(group.getByText(VALUE, { exact: true })).toBeVisible();
  await expect(group.getByText("Romano", { exact: true })).toBeVisible();

  await tidy(page);
});

test("a guest has no Etiquetas entry", async ({ page }) => {
  await signIn(page, say, "guest@estudio.test");
  await page.waitForURL("**/app");
  // The session opens on either of the guest's two studios; they own the other one, which has the entry.
  await expect(switcher(page, say, DEMO_STUDIO).or(switcher(page, say, GUEST_STUDIO))).toBeVisible();
  if (await switcher(page, say, GUEST_STUDIO).isVisible()) {
    await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
  }

  expect(await navLinks(page, say)).not.toContain(say("nav_styles"));
});
