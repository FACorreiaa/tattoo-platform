import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { copy } from "./support.ts";

// What each studio sets for its own intake (Phase 2b): the budgets to choose from and its privacy text. The seed
// gives the demo studio both. The visitor comes back to a finished draft, and nothing is sent.
const say = copy("pt-PT");
const FORM = "/demo/intake";
const DRAFT = {
  source: "instagram",
  coverUp: "no",
  idea: "Uma andorinha em voo.",
  view: "front",
  zone: "forearm",
  side: "left",
  widthCm: "12,5",
  minimumSeen: 6000,
  name: "Rita Visitante",
  phone: "+44 7700 900 398",
};
/** About 5000 characters, the most a studio can write, with a line of markup and a word that cannot wrap. */
const LONG_TEXT = `Início.\n<b>negrito</b> ${"x".repeat(80)}\n\n${"Guardamos o pedido só para te responder.\n".repeat(115)}Fim.`;

test.beforeAll(reseed);

/** Opens `step` for a visitor whose draft has this budget. */
async function openStep(page: Page, step: "contact" | "size", budget: string): Promise<void> {
  await page.addInitScript(
    ([draft]) => {
      localStorage.setItem("tp-intake:demo", JSON.stringify({ savedAt: Date.now(), draft }));
    },
    [{ ...DRAFT, budget }],
  );
  await page.goto(`${FORM}#${step}`);
  await expect(page.getByRole("heading", { level: 1, name: say(`intake_step_${step}`) })).toBeVisible();
}

test("the budgets are the studio's own, and an earlier choice stays", async ({ page }) => {
  await openStep(page, "size", "12000");
  const chips = page.getByRole("radiogroup", { name: say("intake_budget_label") }).getByRole("radio");
  await expect(chips).toHaveText([
    /80\s€/u,
    /120\s€/u,
    /150\s€/u,
    /300\s€/u,
    /600\s€/u,
    say("intake_budget_more"),
    say("intake_budget_unsure"),
  ]);
  await expect(chips.nth(1)).toBeChecked();
  expect(await seriousViolations(page), "axe on the budgets").toStrictEqual([]);
});

test("a visitor reads the studio's privacy text and comes back to the form", async ({ page }) => {
  await openStep(page, "contact", "8000");
  const button = page.getByRole("button", { name: say("intake_privacy") });
  const box = await button.boundingBox();
  expect(box?.height).toBeGreaterThanOrEqual(44);
  await button.click();
  const dialog = page.getByRole("dialog", { name: say("intake_privacy") });
  await expect(dialog.getByText("estúdio de demonstração")).toBeVisible();
  expect(await seriousViolations(page), "axe on the seeded text").toStrictEqual([]);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("a long privacy text scrolls inside the dialog, as it was typed", async ({ page }) => {
  await page.route("**/api/public/studios/demo/intake", async (route) => {
    const response = await route.fetch();
    const intake: unknown = await response.json();
    const own = typeof intake === "object" ? intake : {};
    await route.fulfill({ response, json: { ...own, privacyText: LONG_TEXT } });
  });
  await openStep(page, "contact", "8000");
  await page.getByRole("button", { name: say("intake_privacy") }).click();
  const dialog = page.getByRole("dialog", { name: say("intake_privacy") });
  await expect(dialog.getByText("<b>negrito</b>")).toBeVisible();
  const text = dialog.getByRole("region", { name: say("intake_privacy") });
  const wide = await text.evaluate((region) => region.scrollWidth - region.clientWidth);
  expect(wide, "nothing is cut off at the side").toBe(0);
  // The last line, brought into view as a visitor would: the title and the way out are still there.
  await text.hover();
  await page.mouse.wheel(0, 100_000);
  await expect.poll(() => text.evaluate((region) => region.scrollTop)).toBeGreaterThan(0);
  await expect(dialog.getByRole("heading", { name: say("intake_privacy") })).toBeInViewport({ ratio: 1 });
  await expect(dialog.getByRole("button", { name: say("common_close") })).toBeInViewport({ ratio: 1 });
  expect(await seriousViolations(page), "axe on a long text").toStrictEqual([]);
});
