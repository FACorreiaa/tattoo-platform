import { act, cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import {
  choose,
  keepDraft,
  next,
  on,
  openAt,
  PATH,
  press,
  refuse,
  settle,
  STUDIO,
  STUDIO_NAME,
  SUBMIT,
  travel,
  visitFromStudio,
} from "./intakeHarness.ts";

// The browser's own back and forward, which a phone's gestures are, against what the form shows.

/** From the first step to the summary of the draft in the browser. */
async function goToSummary(): Promise<void> {
  for (const title of [m.intake_step_idea, m.intake_step_placement, m.intake_step_size, m.intake_step_contact]) {
    // oxlint-disable-next-line no-await-in-loop -- one step after the other
    await on(title());
    next();
  }
  await on(m.intake_step_summary());
}

describe("the browser's history", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("leaves the decline screen on back, for the answer that was refused", async () => {
    expect.assertions(2);

    keepDraft({ zone: "fingers" });
    const { history } = openAt(`${PATH}#placement`);
    await on(m.intake_step_placement());
    next();
    await on(m.intake_declined_title({ studio: STUDIO_NAME }));
    await travel(history, -1);

    await expect(on(m.intake_step_placement())).resolves.toBeDefined();

    await travel(history, 1);

    await expect(on(m.intake_declined_title({ studio: STUDIO_NAME }))).resolves.toBeDefined();
  });

  it("does not say no again on forward once the answer was changed", async () => {
    expect.assertions(1);

    keepDraft({ coverUp: "yes" });
    const { history } = openAt(PATH);
    await on(m.intake_step_idea());
    next();
    await on(m.intake_declined_title({ studio: STUDIO_NAME }));
    await travel(history, -1);
    choose(m.intake_cover_label(), m.intake_no());
    await travel(history, 1);

    await expect(on(m.intake_step_idea())).resolves.toBeDefined();
  });

  it("goes back to the summary from a no the studio gave there, and to the step to change the answer", async () => {
    expect.assertions(2);

    keepDraft();
    const { history } = await visitFromStudio({ [SUBMIT]: refuse(422, "declined_placement") });
    await goToSummary();
    press(m.intake_submit());
    await on(m.intake_declined_title({ studio: STUDIO_NAME }));
    await travel(history, -1);

    await expect(on(m.intake_step_summary())).resolves.toBeDefined();

    await travel(history, 1);
    press(m.intake_declined_change());

    await expect(on(m.intake_step_placement())).resolves.toBeDefined();
  });

  it("takes «Voltar» as back: the browser's back then leaves the form from its first step", async () => {
    expect.assertions(2);

    keepDraft();
    const { history } = await visitFromStudio();
    await on(m.intake_step_idea());
    next();
    await on(m.intake_step_placement());
    press(m.intake_back());

    await expect(on(m.intake_step_idea())).resolves.toBeDefined();

    await travel(history, -1);

    expect(history.location.pathname).toBe(STUDIO);
  });

  it("goes a step back with «Voltar» when the form was opened there, and leaves nothing to go forward from", async () => {
    expect.assertions(2);

    keepDraft();
    const { history } = openAt(`${PATH}#size`);
    await on(m.intake_step_size());
    press(m.intake_back());

    await expect(on(m.intake_step_placement())).resolves.toBeDefined();

    await travel(history, -1);

    await expect(on(m.intake_step_placement())).resolves.toBeDefined();
  });

  it("goes back to the summary with «Voltar» from a step opened there", async () => {
    expect.assertions(2);

    keepDraft();
    const { history } = await visitFromStudio();
    await goToSummary();
    press(m.intake_edit_step({ step: m.intake_step_placement() }));
    await on(m.intake_step_placement());
    press(m.intake_back());

    await expect(on(m.intake_step_summary())).resolves.toBeDefined();

    await travel(history, -1);

    await expect(on(m.intake_step_contact())).resolves.toBeDefined();
  });

  it("does not open the steps again once the intake is sent, neither back nor forward", async () => {
    expect.assertions(4);

    keepDraft();
    const { history } = await visitFromStudio();
    await goToSummary();
    press(m.intake_submit());
    await on(m.intake_sent_title());
    await travel(history, 1);

    await expect(on(m.intake_sent_title())).resolves.toBeDefined();

    await travel(history, -1);

    expect(history.location.pathname).toBe(STUDIO);

    await travel(history, 1);

    await expect(on(m.intake_sent_title())).resolves.toBeDefined();
    expect(screen.queryByRole("button", { name: m.intake_next() })).toBeNull();
  });

  it("starts a new request when the visitor comes from the studio's page again", async () => {
    expect.assertions(1);

    keepDraft();
    const { history } = openAt(`${PATH}#summary`);
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await on(m.intake_sent_title());
    act(() => {
      history.push(STUDIO);
    });
    await settle();
    act(() => {
      history.push(PATH);
    });

    await expect(on(m.intake_step_idea())).resolves.toBeDefined();
  });
});
