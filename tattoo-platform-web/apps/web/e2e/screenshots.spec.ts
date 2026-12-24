import path from "node:path";

import { expect, test } from "@playwright/test";

import { animationsSettled } from "./axe.ts";
import { copy, signIn } from "./support.ts";

// Design review only: `TP_SCREENS_DIR=/abs/dir vp exec playwright test screenshots` writes the pages
// there. Skipped in a normal run.
const directory = process.env["TP_SCREENS_DIR"] ?? "";
const DESKTOP = { width: 1440, height: 900 };
const say = copy("pt-PT");

test.skip(directory === "", "set TP_SCREENS_DIR to take design-review screenshots");

test("design review screenshots", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.screenshot({ path: path.join(directory, "login-mobile.png"), fullPage: true });

  await page.goto("/demo");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.screenshot({ path: path.join(directory, "demo-mobile.png"), fullPage: true });

  await signIn(page, say);
  await page.waitForURL("**/app");
  await expect(page.getByRole("region", { name: say("agenda_today_title") })).toBeVisible();
  await page.screenshot({ path: path.join(directory, "app-mobile.png") });
  await page.screenshot({ path: path.join(directory, "app-mobile-full.png"), fullPage: true });

  await page.getByRole("button", { name: say("nav_more") }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  // The sheet rises over `duration-slow`; shoot once no animation is running.
  await animationsSettled(page);
  await page.screenshot({ path: path.join(directory, "app-mobile-menu.png") });
  await page.keyboard.press("Escape");

  await page.setViewportSize(DESKTOP);
  await expect(page.getByRole("navigation")).toBeVisible();
  await page.screenshot({ path: path.join(directory, "app-desktop.png") });

  await page.goto("/login");
  await page.screenshot({ path: path.join(directory, "login-desktop.png") });
  await page.goto("/demo");
  await page.screenshot({ path: path.join(directory, "demo-desktop.png") });
});

test("design review screenshots in light mode", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/login");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.screenshot({ path: path.join(directory, "login-mobile-light.png"), fullPage: true });

  await page.goto("/demo");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.screenshot({ path: path.join(directory, "demo-mobile-light.png"), fullPage: true });

  await signIn(page, say);
  await page.waitForURL("**/app");
  await expect(page.getByRole("region", { name: say("agenda_today_title") })).toBeVisible();
  await page.screenshot({ path: path.join(directory, "app-mobile-light.png") });

  await page.setViewportSize(DESKTOP);
  await expect(page.getByRole("navigation")).toBeVisible();
  await page.screenshot({ path: path.join(directory, "app-desktop-light.png") });
  await page.goto("/app/vip");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.screenshot({ path: path.join(directory, "vip-desktop-light.png") });
});
