import type { RouterHistory } from "@tanstack/react-router";
import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import { keepDraft, next, on, openAt, PATH, press, settle } from "./intakeHarness.ts";

// A browser goes back some time after it is asked to; the tests' history does at once, so here it is told to wait.

const LATER_MS = 5;
const LONG_MS = 5000;

/** On the third step, with the two before it behind. */
async function openOnSize(): Promise<RouterHistory> {
  keepDraft();
  const { history } = openAt(PATH);
  await on(m.intake_step_idea());
  next();
  await on(m.intake_step_placement());
  next();
  await on(m.intake_step_size());
  return history;
}

describe("«Voltar» tapped twice", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it("goes back one step, and one more when it is pressed there", async () => {
    expect.assertions(2);

    const history = await openOnSize();
    const go = history.go.bind(history);
    vi.spyOn(history, "go").mockImplementation((steps) => {
      setTimeout(go, LATER_MS, steps);
    });
    press(m.intake_back());
    press(m.intake_back());
    await settle();

    await expect(on(m.intake_step_placement())).resolves.toBeDefined();

    press(m.intake_back());
    await settle();

    await expect(on(m.intake_step_idea())).resolves.toBeDefined();
  });

  it("asks again when the browser never went", async () => {
    expect.assertions(2);

    const history = await openOnSize();
    const go = vi.spyOn(history, "go").mockImplementation(() => {
      // It never lands.
    });
    press(m.intake_back());
    press(m.intake_back());

    expect(go).toHaveBeenCalledTimes(1);

    vi.spyOn(Date, "now").mockReturnValue(Date.now() + LONG_MS);
    press(m.intake_back());

    expect(go).toHaveBeenCalledTimes(2);
  });
});
