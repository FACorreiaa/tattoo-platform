import type { Locator, Page } from "@playwright/test";
import { expect } from "@playwright/test";

import { copy } from "../support.ts";

// What a visitor finds and does on the public gallery, in the default locale.

const say = copy("pt-PT");

function tile(page: Page, name: string): Locator {
  return page.getByRole("link", { name, exact: true });
}

function filterButton(page: Page, count = 0): Locator {
  const name = count === 0 ? say("studio_gallery_filter") : say("studio_gallery_filter_count", { count: `${count}` });
  return page.getByRole("button", { name, exact: true });
}

function chip(page: Page, name: string): Locator {
  return page.getByRole("button", { name: say("studio_gallery_remove_tag", { name }), exact: true });
}

/** Opens the sheet, turns the values on and applies. */
async function choose(page: Page, button: Locator, names: string[]): Promise<void> {
  await button.click();
  const sheet = page.getByRole("dialog", { name: say("studio_gallery_filter_title") });
  for (const name of names) {
    // oxlint-disable-next-line no-await-in-loop -- one press at a time, as a visitor does
    await sheet.getByRole("button", { name, exact: true }).click();
  }
  await sheet.getByRole("button", { name: say("studio_gallery_filter_apply") }).click();
  await expect(sheet).toHaveCount(0);
}

export { chip, choose, filterButton, tile };
