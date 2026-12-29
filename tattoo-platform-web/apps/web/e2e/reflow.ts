import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";

import { seriousViolations } from "./axe.ts";

// "Zoom and reflow" of DESIGN.md section 11: usable at 320 px wide and at twice the text size, with no
// horizontal scrolling. axe does not see it, so the specs that open a screen ask here.

const SMALLEST = { width: 320, height: 800 };
/** How many of the elements that stick out a failure names. */
const NAMED = 6;
const SETTLES_MS = 3000;
/** A failure is written down and the spec goes on, so that one screen does not hide the next. */
const softly = expect.configure({ soft: true });

/** What sticks out of the page sideways, outside a strip that scrolls on its own; `[]` when nothing does. */
function sticksOut(page: Page): Promise<string[]> {
  return page.evaluate((named) => {
    const root = document.documentElement;
    // The page's own width, not `innerWidth`, which grows with what overflows on a phone.
    if (root.scrollWidth <= root.clientWidth) {
      return [];
    }
    // oxlint-disable-next-line unicorn/consistent-function-scoping -- it runs in the page, which has only what is in here
    const contained = (element: Element): boolean => {
      for (let at = element.parentElement; at !== null && at !== document.body; at = at.parentElement) {
        if (getComputedStyle(at).overflowX !== "visible") {
          return true;
        }
      }
      return false;
    };
    // A word too long for its box sticks out of it, and the box alone does not say so.
    const found = [...document.body.querySelectorAll("*")]
      .map((element) => ({
        element,
        right: Math.max(
          element.getBoundingClientRect().left + element.scrollWidth,
          element.getBoundingClientRect().right,
        ),
      }))
      .filter(({ element, right }) => right > root.clientWidth + 1 && !contained(element))
      .map(({ element, right }) => {
        const text = element.textContent.trim().slice(0, 40);
        return `${element.tagName.toLowerCase()} to ${Math.round(right)} px: ${text}`;
      });
    return [`the page is ${root.scrollWidth} px wide`, ...found.slice(-named)];
  }, NAMED);
}

/** A chart draws itself again a moment after the screen's size changes, so this asks more than once. */
async function expectNothingOut(page: Page, what: string): Promise<void> {
  await softly.poll(() => sticksOut(page), { message: what, timeout: SETTLES_MS }).toStrictEqual([]);
}

/** On the smallest phone nothing sticks out sideways, at the normal text size and at twice it. The page is put back. */
async function expectReflow(page: Page, what: string): Promise<void> {
  const before = page.viewportSize() ?? SMALLEST;
  await page.setViewportSize(SMALLEST);
  await expectNothingOut(page, `${what} at 320 px`);
  const large = await page.addStyleTag({ content: "html { font-size: 200% }" });
  await expectNothingOut(page, `${what} at 320 px and twice the text size`);
  await large.evaluate((style) => {
    if (style instanceof HTMLStyleElement) {
      style.remove();
    }
  });
  await page.setViewportSize(before);
}

/** The page fits the phone, also with large text, and axe finds nothing serious in any theme or mode. */
async function checkScreen(page: Page, what: string): Promise<void> {
  await expectNothingOut(page, `${what} on this phone`);
  await expectReflow(page, what);
  softly(await seriousViolations(page), `axe on ${what}`).toStrictEqual([]);
}

export { checkScreen };
