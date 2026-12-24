import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import { INTAKE, keepDraft, next, on, rules, type, visit } from "./intakeHarness.ts";

const phoneCountry = { prefix: "+351", national: "^[29][0-9]{8}$" };

describe("the phone on the contact step", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    keepDraft();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("needs no code for a number of the studio's country, and the summary shows the one it gets", async () => {
    expect.assertions(2);

    visit({ [INTAKE]: rules({ phoneCountry }) }, "#contact");
    await on(m.intake_step_contact());

    expect(screen.getByText(m.intake_phone_hint_other({ prefix: "+351" }))).toBeDefined();

    type(m.intake_phone_label(), "912 345 678");
    next();
    await on(m.intake_step_summary());

    expect(screen.getByText("+351 912 345 678")).toBeDefined();
  });

  it("needs the code for another country's", async () => {
    expect.assertions(1);

    visit({ [INTAKE]: rules({ phoneCountry }) }, "#contact");
    await on(m.intake_step_contact());
    type(m.intake_phone_label(), "612 345 678");
    next();

    expect(screen.getByText(m.intake_phone_error())).toBeDefined();
  });

  it("needs the code for every number when the studio's country is not known", async () => {
    expect.assertions(2);

    visit({}, "#contact");
    await on(m.intake_step_contact());

    expect(screen.getByText(m.intake_phone_hint())).toBeDefined();

    type(m.intake_phone_label(), "912 345 678");
    next();

    expect(screen.getByText(m.intake_phone_error())).toBeDefined();
  });
});
