import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { contextOptions } from "./support.ts";

// The public page on the narrowest phones and at large text: many studios' names are one long word, and
// breaking it in two is the first thing a visitor would see.

const NAME = "Agulhaemtinta";
const SMALLEST = { width: 320, height: 740 };

/** Answers `/public/studios/outro` with `change` laid over what the API says. */
async function studioWith(page: Page, change: (profile: object) => object): Promise<void> {
  await page.route("**/api/public/studios/outro", async (route) => {
    const response = await route.fetch();
    const studio: unknown = await response.json();
    if (typeof studio !== "object" || studio === null || !("profile" in studio)) {
      throw new Error(`GET /public/studios/outro answered ${JSON.stringify(studio)}`);
    }
    const { profile } = studio;
    await route.fulfill({
      response,
      json: { ...studio, ...change(typeof profile === "object" && profile !== null ? profile : {}) },
    });
  });
}

/** How many lines the page's name takes. */
async function nameLines(page: Page): Promise<number> {
  const lines = await page.getByRole("heading", { level: 1 }).evaluate((element) => {
    const range = document.createRange();
    range.selectNodeContents(element);
    return new Set([...range.getClientRects()].map(({ top }) => Math.round(top))).size;
  });
  return lines;
}

test("a studio name that is one long word stays on one line on small phones", async ({ browser }, testInfo) => {
  const context = await browser.newContext({
    ...contextOptions(testInfo.project.use),
    viewport: { width: 390, height: 740 },
  });
  const page = await context.newPage();
  await studioWith(page, () => ({ name: NAME }));
  await page.goto("/outro");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(NAME);

  for (const width of [390, 360, 320]) {
    // oxlint-disable-next-line no-await-in-loop -- one page, one width at a time
    await page.setViewportSize({ width, height: 740 });
    // oxlint-disable-next-line no-await-in-loop -- one page, one width at a time
    expect(await nameLines(page), `lines at ${width} px`).toBe(1);
  }
  await context.close();
});

test("text at twice its size stays inside the smallest phone, and a short name whole", async ({
  browser,
}, testInfo) => {
  const context = await browser.newContext({ ...contextOptions(testInfo.project.use), viewport: SMALLEST });
  const page = await context.newPage();
  await studioWith(page, (profile) => ({
    name: "Estúdio",
    profile: { ...profile, links: [{ kind: "email", value: "marcacoes@agulhaemtinta.example" }] },
    guestSpots: [{ name: "@um.nome.comprido.de.artista", startsOn: "2027-01-12", endsOn: "2027-01-20" }],
  }));
  await page.goto("/outro");
  await page.addStyleTag({ content: "html { font-size: 200% }" });
  // The hero's, and the footer's, which comes later.
  for (const part of ["main", "contentinfo"] as const) {
    // oxlint-disable-next-line no-await-in-loop -- one after the other, as they come
    await expect(page.getByRole(part).getByRole("link", { name: "marcacoes@agulhaemtinta.example" })).toBeVisible();
  }

  // Not `innerWidth`: a phone zooms out to fit what overflows, and `innerWidth` grows with it.
  const width = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(width, "the page's width").toBe(SMALLEST.width);
  expect(await nameLines(page)).toBe(1);
  await context.close();
});
