import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { copy } from "./support.ts";

const say = copy("pt-PT");

test("the public studio page shows the studio's name", async ({ page }) => {
  await page.goto("/demo");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Estúdio Tinta Demo");
  expect(await seriousViolations(page), "axe on /demo").toStrictEqual([]);
});

test("an unknown studio gets a localized not-found page", async ({ page }) => {
  await page.goto("/nao-existe-estudio");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("studio_not_found_title"));
});

test("the static routes win over the studio page", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("login_title"));

  await page.goto("/auth/verify");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("verify_invalid_title"));
});

test("an unknown deeper path gets the localized not-found page", async ({ page }) => {
  await page.goto("/demo/nada/aqui");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("not_found_title"));
});
