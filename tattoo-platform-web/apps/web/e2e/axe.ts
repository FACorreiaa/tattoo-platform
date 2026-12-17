import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

// The accessibility gate of the e2e suite (DESIGN.md section 11), imported by the specs.

/** React Aria's LiveAnnouncer delays a page's first announcement by 100 ms; this adds a margin. */
const FIRST_ANNOUNCEMENT_MS = 150;

/**
 * Waits, polling every frame, until no finite animation is running. Mid-entrance a sheet or scrim
 * is partly transparent and axe would measure those colours. Infinite ones (skeleton pulse) never
 * finish and are ignored. This cannot see an entrance that has not started yet: React Aria sets
 * `data-entering` a few frames after mounting, so specs that open a sheet before axe also run
 * under reduced motion, where the sheet is instant (DESIGN.md section 10).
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

/**
 * Waits until React Aria's live announcer holds no announcement of an element that is gone. A pending
 * button announces itself by `aria-labelledby` (a `role="img"` node in a visually hidden log, removed
 * after 7 s); when saving navigates away, that button unmounts first and axe would read the leftover
 * node as an image without a name. The page's first announcement lands 100 ms after it is made (React
 * Aria waits for the log to attach, for Safari), so a page that settles faster is given that long first.
 */
async function announcementsSettled(page: Page): Promise<void> {
  await page.waitForTimeout(FIRST_ANNOUNCEMENT_MS);
  await page.waitForFunction(() =>
    [...document.querySelectorAll("[aria-live] [role=img][aria-labelledby]")].every((node) =>
      (node.getAttribute("aria-labelledby") ?? "")
        .split(" ")
        .every((id) => document.querySelector(`#${CSS.escape(id)}`) !== null),
    ),
  );
}

const COLOR_SCHEMES = ["dark", "light"] as const;
/** How many failing nodes a violation names. */
const NODES_SHOWN = 4;

/** The serious and critical violations with the page in `colorScheme`. */
async function violationsIn(page: Page, colorScheme: (typeof COLOR_SCHEMES)[number]): Promise<string[]> {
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
      return `${colorScheme}: ${violation.id}: ${violation.help} (${violation.nodes.length} nodes)\n    ${nodes.join("\n    ")}`;
    });
}

/**
 * Serious and critical axe violations against WCAG 2.2 A and AA, as `scheme: id: help (n nodes)`, in
 * both colour schemes (DESIGN.md section 3: both modes are release requirements). The page follows the
 * system while no mode is stored, so emulating the scheme switches it in place, with no reload and no
 * second sign-in. It is left in dark, the suite's default.
 */
async function seriousViolations(page: Page): Promise<string[]> {
  await animationsSettled(page);
  await announcementsSettled(page);
  // Switching the scheme would fire every `transition-colors` and axe would measure the colours halfway
  // between the two modes. Transitions stay off while axe reads the page, and come back afterwards.
  const noTransitions = await page.addStyleTag({ content: "*, *::before, *::after { transition: none !important; }" });
  const found: string[] = [];
  for (const colorScheme of COLOR_SCHEMES) {
    // oxlint-disable-next-line no-await-in-loop -- one scheme at a time: axe reads the page as it is
    found.push(...(await violationsIn(page, colorScheme)));
  }
  await noTransitions.evaluate((style) => {
    if (style instanceof HTMLStyleElement) {
      style.remove();
    }
  });
  return found;
}

export { seriousViolations };
