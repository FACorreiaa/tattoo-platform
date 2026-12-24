import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

import type { Theme } from "../src/ui/themes.ts";
import { THEMES } from "../src/ui/themes.ts";

// The accessibility gate of the e2e suite (DESIGN.md section 11), imported by the specs.

/**
 * Waits, polling every frame, until no finite animation is running. Mid-entrance a sheet or scrim
 * is partly transparent and axe would measure those colours. Infinite ones (skeleton pulse) never
 * finish and are ignored. A Radix dialog or sheet starts its entrance as it mounts, so a spec that waits
 * for it to be visible and then calls this sees the animation running.
 */
async function animationsSettled(page: Page): Promise<void> {
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every(
        (animation) =>
          animation.playState !== "running" || animation.effect?.getComputedTiming().iterations === Infinity,
      ),
  );
}

const COLOR_SCHEMES = ["dark", "light"] as const;
/** How many failing nodes a violation names. */
const NODES_SHOWN = 4;

/** The serious and critical violations with the page in `theme` and `colorScheme`. */
async function violationsIn(page: Page, theme: Theme, colorScheme: (typeof COLOR_SCHEMES)[number]): Promise<string[]> {
  await page.evaluate((name) => {
    document.documentElement.dataset["theme"] = name;
  }, theme);
  await page.emulateMedia({ colorScheme });
  // The class follows the media query a task later.
  await page.waitForFunction(
    (dark) => document.documentElement.classList.contains("dark") === dark,
    colorScheme === "dark",
  );
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"])
    .analyze();
  return results.violations
    .filter((violation) => violation.impact === "serious" || violation.impact === "critical")
    .map((violation) => {
      // The first few nodes by selector, with axe's own reason (for contrast: the two colours and the ratio).
      const nodes = violation.nodes
        .slice(0, NODES_SHOWN)
        .map((node) => `${node.target.join(" ")}: ${node.any[0]?.message ?? node.failureSummary ?? ""}`);
      return `${theme} ${colorScheme}: ${violation.id}: ${violation.help} (${violation.nodes.length} nodes)\n    ${nodes.join("\n    ")}`;
    });
}

/**
 * Serious and critical axe violations against WCAG 2.2 A and AA, as `theme scheme: id: help (n nodes)`,
 * in every theme of src/ui/themes.ts and both colour schemes (DESIGN.md section 3: both modes are release requirements). The page follows the
 * system while no mode is stored, so emulating the scheme switches it in place, with no reload and no
 * second sign-in. It is left in dark, the suite's default.
 */
async function seriousViolations(page: Page): Promise<string[]> {
  await animationsSettled(page);
  // Switching the scheme would fire every `transition-colors` and axe would measure the colours halfway
  // between the two modes. Transitions stay off while axe reads the page, and come back afterwards.
  // The console's tab bar covers half of whatever row sits at the foot of the screen, which axe reports as a target
  // too small. A scroll uncovers the row, so meanwhile the bar stands at the end of the page, where both are still
  // checked. console-nav.spec.ts checks that focus is never under it.
  const whileScanning = await page.addStyleTag({
    content: "*, *::before, *::after { transition: none !important; } [data-tab-bar] { position: static !important; }",
  });
  const found: string[] = [];
  const shipped = await page.evaluate(() => document.documentElement.dataset["theme"] ?? "");
  for (const theme of THEMES) {
    for (const colorScheme of COLOR_SCHEMES) {
      // oxlint-disable-next-line no-await-in-loop -- one look at a time: axe reads the page as it is
      found.push(...(await violationsIn(page, theme, colorScheme)));
    }
  }
  await page.evaluate((name) => {
    document.documentElement.dataset["theme"] = name;
  }, shipped);
  await whileScanning.evaluate((style) => {
    if (style instanceof HTMLStyleElement) {
      style.remove();
    }
  });
  return found;
}

export { animationsSettled, seriousViolations };
