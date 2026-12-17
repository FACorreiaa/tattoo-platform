import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { isDark, MODE_STORAGE_KEY, parseMode, readMode, setMode, startColorMode, subscribeMode } from "./colorMode.ts";

/** A `matchMedia` whose dark preference the test controls and can flip. */
function fakeSystem(prefersDark: boolean): { flip: (dark: boolean) => void } {
  let matches = prefersDark;
  const handlers = new Set<() => void>();
  vi.stubGlobal("matchMedia", (query: string) => ({
    get matches() {
      return query.includes("dark") && matches;
    },
    addEventListener: (_type: string, handler: () => void) => handlers.add(handler),
    removeEventListener: (_type: string, handler: () => void) => handlers.delete(handler),
  }));
  return {
    flip(dark: boolean) {
      matches = dark;
      for (const handler of handlers) {
        handler();
      }
    },
  };
}

describe("color mode", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.className = "";
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  describe(parseMode, () => {
    it("accepts the three modes and falls back to system", () => {
      expect(parseMode("light")).toBe("light");
      expect(parseMode("dark")).toBe("dark");
      expect(parseMode("system")).toBe("system");
      expect(parseMode("sepia")).toBe("system");
      // oxlint-disable-next-line unicorn/no-null -- localStorage's own "absent"
      expect(parseMode(null)).toBe("system");
    });
  });

  describe(isDark, () => {
    it("follows the system only in system mode", () => {
      expect(isDark("system", true)).toBe(true);
      expect(isDark("system", false)).toBe(false);
      expect(isDark("light", true)).toBe(false);
      expect(isDark("dark", false)).toBe(true);
    });
  });

  describe(setMode, () => {
    it("saves the choice, sets .dark and tells subscribers", () => {
      fakeSystem(false);
      const listener = vi.fn<() => void>();
      const unsubscribe = subscribeMode(listener);

      setMode("dark");

      expect(localStorage.getItem(MODE_STORAGE_KEY)).toBe("dark");
      expect(readMode()).toBe("dark");
      expect(document.documentElement.classList.contains("dark")).toBe(true);
      expect(listener).toHaveBeenCalledTimes(1);

      setMode("light");

      expect(document.documentElement.classList.contains("dark")).toBe(false);

      unsubscribe();
    });
  });

  describe(startColorMode, () => {
    it("follows the system as it changes while the mode is system", () => {
      const system = fakeSystem(false);
      const stop = startColorMode();

      expect(document.documentElement.classList.contains("dark")).toBe(false);

      system.flip(true);

      expect(document.documentElement.classList.contains("dark")).toBe(true);

      stop();
    });

    it("ignores the system once the visitor has chosen", () => {
      const system = fakeSystem(false);
      localStorage.setItem(MODE_STORAGE_KEY, "light");
      const stop = startColorMode();

      system.flip(true);

      expect(document.documentElement.classList.contains("dark")).toBe(false);

      stop();
    });
  });
});
