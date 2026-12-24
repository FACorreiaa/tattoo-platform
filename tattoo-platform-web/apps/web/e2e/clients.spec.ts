import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { copy, signIn } from "./support.ts";

const say = copy("pt-PT");
const GUEST = "guest@estudio.test";
const CLIENT_PAGE = /\/app\/clients\/[\da-f-]{36}$/u;

// The seed never deletes clients, so each run adds one more "Ana Teste": the spec finds its own by id.
test("the owner creates a client, finds her by search, edits her Instagram and assigns the guest", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");

  await page.getByRole("link", { name: say("nav_clients") }).click();
  await page.waitForURL("**/app/clients");
  await page.getByRole("link", { name: say("clients_new") }).click();
  await page.waitForURL("**/app/clients/new");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("clients_new"));
  await expect(page.getByLabel(say("client_phone_label"))).toHaveValue("+351 ");
  expect(await seriousViolations(page), "axe on /app/clients/new").toStrictEqual([]);

  await page.getByLabel(say("client_name_label")).fill("Ana Teste");
  await page.getByLabel(say("client_phone_label")).fill("+44 7700 900111");
  await page.getByRole("button", { name: say("client_create") }).click();
  await page.waitForURL(CLIENT_PAGE);
  const clientPath = new URL(page.url()).pathname;
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ana Teste");
  await expect(page.getByText("+447700900111")).toBeVisible();
  expect(await seriousViolations(page), "axe on the client page").toStrictEqual([]);

  await page.getByRole("link", { name: say("clients_back") }).click();
  await page.waitForURL("**/app/clients");
  await page.getByRole("searchbox", { name: say("clients_search_label") }).fill("Ana Teste");
  await expect(page).toHaveURL(/[?&]q=Ana/u);
  const row = page.locator(`a[href="${clientPath}"]`);
  await expect(row).toBeVisible();
  await expect(page.getByText("Beatriz Santos")).toHaveCount(0);
  expect(await seriousViolations(page), "axe on the search").toStrictEqual([]);
  await row.click();
  await page.waitForURL(`**${clientPath}`);

  await page.getByRole("button", { name: say("client_edit") }).click();
  const instagram = page.getByLabel(say("client_instagram_label"));
  await instagram.fill("@Ana.Teste.E2E");
  expect(await seriousViolations(page), "axe on the edit form").toStrictEqual([]);
  await page.getByRole("button", { name: say("client_save") }).click();
  await expect(page.getByText("@ana.teste.e2e")).toBeVisible();
  await expect(page.getByText("+447700900111")).toBeVisible();

  const assign = page.getByLabel(say("client_assign_label"));
  const guestOption = await assign.locator("option", { hasText: GUEST }).getAttribute("value");
  expect(guestOption, "the guest is in the member list").toBeTruthy();
  await assign.selectOption(guestOption ?? "");
  await page.getByRole("button", { name: say("client_assign_submit") }).click();
  await expect(page.getByRole("button", { name: say("client_unassign_named", { email: GUEST }) })).toBeVisible();
  expect(await seriousViolations(page), "axe with the guest assigned").toStrictEqual([]);
});
