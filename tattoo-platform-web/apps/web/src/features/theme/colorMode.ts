// `null` is localStorage's own "absent".
/* oxlint-disable unicorn/no-null */

/** Light, dark, or whatever the visitor's system says (DESIGN.md section 3, "Light and dark"). */
type ColorMode = "light" | "dark" | "system";

const COLOR_MODES: readonly ColorMode[] = ["light", "dark", "system"];
/** Where the choice lives. The inline script in index.html reads the same key before first paint. */
const MODE_STORAGE_KEY = "tp.mode";
const DARK_QUERY = "(prefers-color-scheme: dark)";

/** A stored value if it is a mode; otherwise `system`. Pure. */
function parseMode(stored: string | null): ColorMode {
  return COLOR_MODES.find((mode) => mode === stored) ?? "system";
}

/** Whether `mode` renders dark, given whether the system prefers dark. Pure. */
function isDark(mode: ColorMode, prefersDark: boolean): boolean {
  return mode === "dark" || (mode === "system" && prefersDark);
}

function readMode(): ColorMode {
  try {
    return parseMode(localStorage.getItem(MODE_STORAGE_KEY));
  } catch {
    // Storage blocked (private mode, a sandboxed frame): follow the system.
    return "system";
  }
}

function systemPrefersDark(): boolean {
  return globalThis.matchMedia(DARK_QUERY).matches;
}

/**
 * Puts `mode` on the page: `.dark` on <html>, and the browser chrome (`theme-color`) in the theme's own
 * background, read from the stylesheet so it follows whichever theme is active.
 */
function applyMode(mode: ColorMode): void {
  const root = document.documentElement;
  root.classList.toggle("dark", isDark(mode, systemPrefersDark()));
  const background = getComputedStyle(root).getPropertyValue("--background").trim();
  const meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (meta !== null && background !== "") {
    meta.content = background;
  }
}

const listeners = new Set<() => void>();

function notify(): void {
  for (const listener of listeners) {
    listener();
  }
}

/** Saves the choice, applies it, and tells subscribers (the mode toggle). */
function setMode(mode: ColorMode): void {
  try {
    localStorage.setItem(MODE_STORAGE_KEY, mode);
  } catch {
    // Storage blocked: the choice lasts until the page is closed.
  }
  applyMode(mode);
  notify();
}

/** For `useSyncExternalStore`: called when the mode changes here, in another tab, or in the system. */
function subscribeMode(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * Applies the stored mode and keeps it applied: when the system switches (in `system` mode) and when
 * another tab saves a choice. Called once, from main.tsx. Returns the cleanup, for tests.
 */
function startColorMode(): () => void {
  const reapply = (): void => {
    applyMode(readMode());
    notify();
  };
  const onStorage = (event: StorageEvent): void => {
    if (event.key === MODE_STORAGE_KEY) {
      reapply();
    }
  };
  const query = globalThis.matchMedia(DARK_QUERY);
  query.addEventListener("change", reapply);
  globalThis.addEventListener("storage", onStorage);
  applyMode(readMode());
  return () => {
    query.removeEventListener("change", reapply);
    globalThis.removeEventListener("storage", onStorage);
  };
}

export type { ColorMode };
export { COLOR_MODES, MODE_STORAGE_KEY, isDark, parseMode, readMode, setMode, startColorMode, subscribeMode };
