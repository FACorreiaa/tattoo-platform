import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { contextOptions, copy, DEMO_OWNER, signIn } from "./support.ts";

// The console's frame on a phone: the tabs at the foot, "Mais" and the account menu. One sign-in for them all.
test.describe.configure({ mode: "serial" });

const say = copy("pt-PT");
const TABS_WALKED = 25;
const made: { page?: Page } = {};

function phone(): Page {
  if (made.page === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return made.page;
}

test.beforeAll(async ({ browser }, testInfo) => {
  const context = await browser.newContext(contextOptions(testInfo.project.use));
  const page = await context.newPage();
  made.page = page;
  // Instant menus, so axe never measures one mid-entrance (DESIGN.md section 10).
  await page.emulateMedia({ reducedMotion: "reduce" });
  await signIn(page, say);
  await page.waitForURL("**/app");
});

test.afterAll(async () => {
  await made.page?.context().close();
});

function account(name = say("account_menu")): ReturnType<Page["getByRole"]> {
  return phone().getByRole("button", { name: `${name} ${DEMO_OWNER}` });
}

test("Mais opens the other screens, passes axe, and is current on one of them", async () => {
  const page = phone();
  const more = page.getByRole("button", { name: say("nav_more") });
  await more.click();
  const sheet = page.getByRole("dialog", { name: say("nav_more") });
  await expect(sheet.getByRole("link", { name: say("nav_vip") })).toBeVisible();
  expect(await seriousViolations(page), "axe with Mais open").toStrictEqual([]);

  await sheet.getByRole("link", { name: say("nav_vip") }).click();
  await page.waitForURL("**/app/vip");
  await expect(sheet).toHaveCount(0);
  await expect(more).toHaveAttribute("aria-current", "true");
  expect(await seriousViolations(page), "axe with the tabs").toStrictEqual([]);
});

test("the language changes by keyboard, and the account button has the focus again", async () => {
  const page = phone();
  await account().press("Enter");
  await expect(page.getByRole("menu")).toBeVisible();
  expect(await seriousViolations(page), "axe with the account menu open").toStrictEqual([]);
  await page.getByRole("menuitemradio", { name: "English" }).press("Enter");

  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(account(copy("en")("account_menu"))).toBeFocused();

  await page.keyboard.press("Enter");
  await page.getByRole("menuitemradio", { name: "Português" }).press("Enter");
  await expect(account()).toBeFocused();
});

for (const viewport of [
  { width: 390, height: 664 },
  { width: 768, height: 700 },
]) {
  test(`what has focus is never under the tabs (${viewport.width} px)`, async () => {
    const page = phone();
    await page.setViewportSize(viewport);
    await page.goto("/app/clients");
    await expect(page.getByTestId("client-row").first()).toBeVisible();
    for (let step = 0; step < TABS_WALKED; step += 1) {
      // oxlint-disable-next-line no-await-in-loop -- one key after another
      await page.keyboard.press("Tab");
      // oxlint-disable-next-line no-await-in-loop -- one key after another
      const hidden = await page.evaluate(() => {
        const focused = document.activeElement;
        const bar = document.querySelector("[data-tab-bar]");
        if (focused === null || bar === null || bar.contains(focused)) {
          return 0;
        }
        return focused.getBoundingClientRect().bottom - bar.getBoundingClientRect().top;
      });
      expect(hidden, `pixels under the tabs after ${step + 1} tabs`).toBeLessThanOrEqual(0);
    }
  });
}

test("the tabs hold at twice the text size on the smallest phone", async () => {
  const page = phone();
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto("/app/vip");
  await page.addStyleTag({ content: "html { font-size: 200% }" });
  const bar = page.getByRole("navigation", { name: say("shell_nav_label") });
  await expect(bar).toBeVisible();
  const spill = await bar.evaluate((element) =>
    [...element.querySelectorAll("a, button")]
      .filter((tab) => tab.scrollWidth > tab.clientWidth)
      .map((tab) => tab.textContent),
  );
  expect(spill, "tabs wider than their place").toStrictEqual([]);
});
