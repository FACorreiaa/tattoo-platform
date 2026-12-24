import { expect, test } from "@playwright/test";

import { contextOptions } from "./support.ts";

// The public page's name on the narrowest phones: many studios' names are one long word, and breaking it
// in two is the first thing a visitor would see.

const NAME = "Agulhaemtinta";

test("a studio name that is one long word stays on one line on small phones", async ({ browser }, testInfo) => {
  const context = await browser.newContext({
    ...contextOptions(testInfo.project.use),
    viewport: { width: 390, height: 740 },
  });
  const page = await context.newPage();
  await page.route("**/api/public/studios/outro", async (route) => {
    const response = await route.fetch();
    const studio: unknown = await response.json();
    if (typeof studio !== "object" || studio === null) {
      throw new Error(`GET /public/studios/outro answered ${JSON.stringify(studio)}`);
    }
    await route.fulfill({ response, json: { ...studio, name: NAME } });
  });
  await page.goto("/outro");
  const heading = page.getByRole("heading", { level: 1 });
  await expect(heading).toHaveText(NAME);

  for (const width of [390, 360, 320]) {
    // oxlint-disable-next-line no-await-in-loop -- one page, one width at a time
    await page.setViewportSize({ width, height: 740 });
    // oxlint-disable-next-line no-await-in-loop -- one page, one width at a time
    const lines = await heading.evaluate((element) => {
      const range = document.createRange();
      range.selectNodeContents(element);
      return new Set([...range.getClientRects()].map(({ top }) => Math.round(top))).size;
    });
    expect(lines, `lines at ${width} px`).toBe(1);
  }
  await context.close();
});
