// The test reads and runs the files as the browser gets them, so it needs the disk.
/* oxlint-disable import/no-nodejs-modules */

import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";

import { describe, expect, it } from "vite-plus/test";

import { isDark, MODE_STORAGE_KEY, parseMode } from "./colorMode.ts";

// Vitest runs from the workspace root or from this package, so the path hangs off this file.
const web = `${import.meta.dirname}/../../..`;
const shell = readFileSync(`${web}/index.html`, "utf8");

/** Whether `public/color-mode.js` puts `.dark` on the page. `stored` undefined: storage is blocked. */
function paintsDark(stored: string | null | undefined, prefersDark: boolean): boolean {
  const classes = new Set<string>();
  runInNewContext(readFileSync(`${web}/public/color-mode.js`, "utf8"), {
    localStorage: {
      getItem(key: string) {
        if (stored === undefined) {
          throw new Error("storage is blocked");
        }
        return key === MODE_STORAGE_KEY ? stored : undefined;
      },
    },
    matchMedia: (query: string) => ({ matches: query === "(prefers-color-scheme: dark)" && prefersDark }),
    document: { documentElement: { classList: { add: (name: string) => classes.add(name) } } },
  });
  return classes.has("dark");
}

describe("light or dark before first paint", () => {
  it("has no inline script in the shell: production's policy is script-src 'self'", () => {
    const page = new DOMParser().parseFromString(shell, "text/html");
    const inline = [...page.querySelectorAll("script")].filter((script) => !script.hasAttribute("src"));

    expect(inline).toStrictEqual([]);
  });

  it("runs the mode script before the page paints: in the head, neither deferred nor a module", () => {
    const page = new DOMParser().parseFromString(shell, "text/html");
    const script = page.querySelector('head > script[src="/color-mode.js"]');

    expect(script?.getAttributeNames()).toStrictEqual(["src"]);
  });

  // oxlint-disable-next-line unicorn/no-null -- localStorage's own "absent"
  it.each(["light", "dark", "system", "sepia", null])("agrees with colorMode.ts when %s is stored", (stored) => {
    for (const prefersDark of [true, false]) {
      expect(paintsDark(stored, prefersDark)).toBe(isDark(parseMode(stored), prefersDark));
    }
  });

  it("follows the system when storage is blocked", () => {
    expect(paintsDark(undefined, true)).toBe(true);
    expect(paintsDark(undefined, false)).toBe(false);
  });
});
