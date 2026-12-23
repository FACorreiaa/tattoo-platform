import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { gated, json } from "@/testing/stubApi.ts";

import type { PublicIntake } from "./decline.ts";
import {
  bodies,
  INTAKE,
  keepDraft,
  on,
  openAt,
  PATH,
  press,
  refuse,
  rules,
  SESSIONS,
  settle,
  speak,
  SUBMIT,
  travel,
  type,
} from "./intakeHarness.ts";
import { goToSummary } from "./intakeSteps.ts";
import { offering, STYLES } from "./styleHarness.ts";

// The browser's back reaches the steps while the request is on its way. What is changed there would neither be
// sent nor kept, so nothing can be.

const CREATED = 201;
const STEPS = [
  m.intake_step_contact,
  m.intake_step_size,
  m.intake_step_placement,
  m.intake_step_idea,
  m.intake_step_style,
];
/** A minimum to confirm, and the other fields that only some answers bring. */
const EVERY_FIELD = { source: "referral", referrerName: "Rui", budget: "more", budgetEuros: "300" } as const;

/** The form's controls on this step, and those the visitor can use. */
function controls(): { all: Element[]; free: Element[] } {
  const all = [...document.querySelectorAll("form :is(input, select, textarea, button)")];
  const held = "[disabled], [aria-disabled=true], fieldset[disabled] *";
  return { all, free: all.filter((control) => !control.matches(held)) };
}

/** Goes back through every step from the summary: how many had controls, and the ones in use. */
async function walkBack(history: ReturnType<typeof openAt>["history"]): Promise<{ steps: number; free: string[] }> {
  let steps = 0;
  const free: string[] = [];
  for (const title of STEPS) {
    // oxlint-disable-next-line no-await-in-loop -- one step after the other
    await travel(history, -1);
    // oxlint-disable-next-line no-await-in-loop -- as above
    await on(title());
    const found = controls();
    steps += Math.min(found.all.length, 1);
    free.push(...found.free.map((control) => `${title()}: ${control.outerHTML}`));
  }
  return { steps, free };
}

/** From the style step to a send, with every step behind it. */
async function sendFromStart(
  routes: Routes,
  styles: PublicIntake["styles"] = STYLES,
): Promise<{ seen: SeenRequest[]; history: ReturnType<typeof openAt>["history"] }> {
  keepDraft(EVERY_FIELD);
  const intake = rules({ styles, privacyText: "Só para te responder." });
  const opened = openAt(PATH, { ...offering(styles), [INTAKE]: intake, ...routes });
  await on(m.intake_step_style());
  press(m.intake_style_unsure());
  await goToSummary();
  press(m.intake_submit());
  await settle();
  return opened;
}

describe("the fields while the request is on its way", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("are held on every step, and given back when the studio refuses", async () => {
    expect.assertions(2);

    const { handler, open } = gated(refuse(429, "too_many_intakes"));
    const { history } = await sendFromStart({ [SUBMIT]: handler });

    await expect(walkBack(history)).resolves.toStrictEqual({ steps: STEPS.length, free: [] });

    await travel(history, 1);
    open();
    await settle();
    await on(m.intake_step_summary());

    expect(controls().free).toHaveLength(controls().all.length);
  });

  it("include the button of the studio's privacy text", async () => {
    expect.assertions(2);

    const { handler, open } = gated(refuse(429, "too_many_intakes"));
    const { history } = await sendFromStart({ [SUBMIT]: handler });
    await travel(history, -1);
    await on(m.intake_step_contact());
    const button = screen.getByRole("button", { name: m.intake_privacy() });

    expect(controls().all).toContain(button);
    expect(controls().free).not.toContain(button);

    open();
    await settle();
  });

  it("are held on every step after a change of language", async () => {
    expect.assertions(1);

    const { history } = await sendFromStart({ [SUBMIT]: gated(refuse(429, "too_many_intakes")).handler });
    await speak("en");
    await on(m.intake_step_summary());

    await expect(walkBack(history)).resolves.toStrictEqual({ steps: STEPS.length, free: [] });
  });

  it("have no say in what is sent once «Enviar» was pressed, nor in what is confirmed", async () => {
    expect.assertions(3);

    const { handler, open } = gated(json(CREATED, { token: "t1", expiresAt: "2026-12-29T10:00:00Z" }));
    const { history, seen } = await sendFromStart({ [SESSIONS]: handler });
    await travel(history, -4);
    await on(m.intake_step_idea());
    // No visitor can: a browser gives a held field no input, which the tests' DOM does.
    type(m.intake_idea_label(), "Outra ideia.");
    open();
    await settle();
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)).toMatchObject([{ idea: "Uma andorinha em voo." }]);
    expect(screen.getByText("Uma andorinha em voo.")).toBeDefined();
    expect(screen.queryByText("Outra ideia.")).toBeNull();
  });
});
