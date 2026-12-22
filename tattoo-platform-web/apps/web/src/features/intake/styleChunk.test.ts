import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import { on, press } from "./intakeHarness.ts";
import type { loadStylePosts } from "./loadStylePosts.ts";
import { open, pick } from "./styleHarness.ts";

vi.mock(import("./loadStylePosts.ts"), () => ({
  loadStylePosts: vi.fn<typeof loadStylePosts>(() => Promise.reject(new TypeError("Failed to fetch"))),
}));

describe("the pictures' code", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("does not stop the form when it does not arrive: the portfolio is offered instead", async () => {
    expect.assertions(2);

    await open();
    await pick("Fineline");

    expect(screen.getByText(m.intake_style_failed())).toBeDefined();

    press(m.intake_style_confirm());

    await expect(on(m.intake_step_idea())).resolves.toBeDefined();
  });
});
