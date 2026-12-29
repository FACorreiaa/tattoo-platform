import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";

// "Keyboard", "Focus" and "Reduced motion" of DESIGN.md section 11, on any screen: what axe does not see.

/** More than the controls of the longest screen. */
const MOST_STOPS = 250;
const softly = expect.configure({ soft: true });

/** What is wrong with where the focus is; undefined when nothing is, and "end" once it has left the page. */
function atFocus(page: Page): Promise<string | undefined> {
  return page.evaluate(() => {
    const at = document.activeElement;
    if (!(at instanceof HTMLElement) || at === document.body) {
      return "end";
    }
    // A date field keeps the focus while Tab goes from its day to its month.
    const last = document.querySelector<HTMLElement>('[data-walked="last"]');
    if (at === last) {
      return undefined;
    }
    if (at.dataset["walked"] !== undefined) {
      return "end";
    }
    if (last !== null) {
      last.dataset["walked"] = "";
    }
    at.dataset["walked"] = "last";
    const { left, top, width, height } = at.getBoundingClientRect();
    const name = `${at.tagName.toLowerCase()} "${(at.getAttribute("aria-label") ?? at.textContent).trim().slice(0, 40)}"`;
    const { outlineStyle, outlineWidth } = getComputedStyle(at);
    // oxlint-disable-next-line unicorn/prefer-number-coercion -- "2px" is no number to `Number`
    if (outlineStyle === "none" || Number.parseFloat(outlineWidth) < 2) {
      return `${name} has no focus ring`;
    }
    const label = at instanceof HTMLInputElement ? at.labels?.[0] : undefined;
    const shows = [0.1, 0.5, 0.9].some((part) => {
      const seen = document.elementFromPoint(left + width / 2, top + height * part);
      return seen !== null && (at.contains(seen) || seen.contains(at) || label?.contains(seen) === true);
    });
    return shows ? undefined : `${name} is out of sight, or behind something`;
  });
}

/** The controls the walk never came to. One of a set that the arrows move through stands for the others (radios). */
function missed(page: Page): Promise<string[]> {
  return page.evaluate(() =>
    [...document.querySelectorAll<HTMLElement>("a[href], button, input, select, textarea, summary")]
      .filter(
        (element) =>
          element.dataset["walked"] === undefined &&
          !element.matches(":disabled, [tabindex='-1'], [aria-hidden='true'], [inert] *, [aria-hidden='true'] *") &&
          !(element instanceof HTMLInputElement && element.type === "radio") &&
          element.checkVisibility({ visibilityProperty: true }),
      )
      .map(
        (element) => `Tab never comes to ${element.tagName.toLowerCase()} "${element.textContent.trim().slice(0, 40)}"`,
      ),
  );
}

/** Every control is reached with Tab alone, shows its focus ring, and is not under a bar when it has the focus. */
async function expectKeyboard(page: Page, what: string): Promise<void> {
  const wrong: string[] = [];
  for (let stop = 0; stop < MOST_STOPS; stop += 1) {
    // oxlint-disable-next-line no-await-in-loop -- one key after another
    await page.keyboard.press("Tab");
    // oxlint-disable-next-line no-await-in-loop -- as above
    const found = await atFocus(page);
    if (found === "end") {
      break;
    }
    if (found !== undefined) {
      wrong.push(found);
    }
  }
  softly([...wrong, ...(await missed(page))], `the keyboard on ${what}`).toStrictEqual([]);
}

/** With reduced motion asked for, nothing moves or fades for longer than a frame. */
async function expectStill(page: Page, what: string): Promise<void> {
  await page.emulateMedia({ reducedMotion: "reduce" });
  const moving = await page.evaluate(() => {
    // oxlint-disable-next-line unicorn/consistent-function-scoping -- it runs in the page, which has only what is in here
    const longest = (times: string): number =>
      Math.max(...times.split(",").map((time) => Number(time.replace("s", ""))));
    return [...document.body.querySelectorAll("*")]
      .filter((element) => {
        const { animationName, animationDuration, transitionDuration } = getComputedStyle(element);
        return longest(transitionDuration) > 0.02 || (animationName !== "none" && longest(animationDuration) > 0.02);
      })
      .map((element) => `${element.tagName.toLowerCase()}.${element.getAttribute("class")?.slice(0, 80) ?? ""}`);
  });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  softly(moving, `what moves on ${what} with reduced motion`).toStrictEqual([]);
}

export { expectKeyboard, expectStill };
