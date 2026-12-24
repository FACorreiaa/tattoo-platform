import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import { readDraft } from "./draftStorage.ts";
import { bodies, keepDraft, on, press, SESSIONS, settle, SUBMIT, visit } from "./intakeHarness.ts";

vi.mock(import("./sendIntake.ts"), () => {
  // The chunk of a release that is gone.
  throw new Error("404");
});

describe("the code that sends the request", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    keepDraft();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("asks for a reload when it does not arrive, with the answers kept and nothing sent", async () => {
    expect.assertions(5);

    const seen = visit({}, "#summary");
    await on(m.intake_step_summary());

    expect(screen.queryByRole("alert")).toBeNull();

    press(m.intake_submit());
    await settle();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_reload());
    expect(readDraft("demo").idea).toBe("Uma andorinha em voo.");
    expect(bodies(seen, SESSIONS)).toHaveLength(0);
    expect(bodies(seen, SUBMIT)).toHaveLength(0);
  });
});
