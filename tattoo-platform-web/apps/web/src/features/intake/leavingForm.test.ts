import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { held, json } from "@/testing/stubApi.ts";

import { STUDIO_TEXT } from "./harnessPages.ts";
import {
  keepDraft,
  on,
  openAt,
  PATH,
  press,
  refuse,
  settle,
  speak,
  STUDIO,
  STUDIO_DATA,
  STUDIO_NAME,
  SUBMIT,
} from "./intakeHarness.ts";

// The studio's page loads its data before it shows, and until then the form is still what the visitor sees.

const OK = 200;
const CREATED = 201;

function heading(): string | null {
  return screen.getByRole("heading", { level: 1 }).textContent;
}

async function leave(): Promise<void> {
  fireEvent.click(screen.getByRole("link", { name: m.post_back({ studio: STUDIO_NAME }) }));
  await settle();
}

describe("on the way to the studio's page", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it.each<[string, Handler, () => string]>([
    ["the confirmation", json(CREATED, { replyDays: 2 }), m.intake_sent_title],
    [
      "the studio's no",
      refuse(422, "declined_placement"),
      (): string => m.intake_declined_title({ studio: STUDIO_NAME }),
    ],
  ])("keeps %s, and the focus on it, until that page shows", async (_name, answer, title) => {
    expect.assertions(4);

    const { handler, release } = held();
    keepDraft();
    openAt(`${PATH}#summary`, { [STUDIO_DATA]: handler, [SUBMIT]: answer });
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await on(title());
    await leave();

    expect(heading()).toBe(title());
    expect(document.activeElement?.textContent).toBe(title());

    release(Response.json({}, { status: OK }));

    await expect(screen.findByText(STUDIO_TEXT)).resolves.toBeDefined();
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
  });

  it("keeps the confirmation through a change of language", async () => {
    expect.assertions(1);

    keepDraft();
    openAt(`${PATH}#summary`, { [STUDIO_DATA]: held().handler });
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await on(m.intake_sent_title());
    await leave();
    await speak("en");

    expect(heading()).toBe(m.intake_sent_title());
  });

  it("keeps the step, and a refusal that arrives meanwhile does not bring the visitor back", async () => {
    expect.assertions(3);

    const { handler, release } = held();
    keepDraft();
    const { history } = openAt(`${PATH}#summary`, { [STUDIO_DATA]: held().handler, [SUBMIT]: handler });
    await on(m.intake_step_summary());
    press(m.intake_submit());
    act(() => {
      history.push(STUDIO);
    });
    await settle();

    await expect(on(m.intake_step_summary())).resolves.toBeDefined();

    release(Response.json({ code: "invalid_phone", message: "x" }, { status: 422 }));
    await settle();

    expect(history.location.pathname).toBe(STUDIO);
    expect(history.location.hash).toBe("");
  });
});
