import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { gated, offline } from "@/testing/stubApi.ts";

import type { IntakeDraft } from "./draftStorage.ts";
import { readDraft } from "./draftStorage.ts";
import {
  INTAKE,
  keepDraft,
  KNOWN,
  on,
  press,
  refuse,
  rules,
  settle,
  speak,
  STUDIO_NAME,
  SUBMIT,
  visit,
  VISITOR,
} from "./intakeHarness.ts";

// Another language remounts the page while the request is on its way: the answer is for the new one.

/** Sends the draft, changes the language, and only then lets the API give its `answer`. */
async function answerLate(answer: Handler, routes: Routes = {}): Promise<void> {
  const { handler, open } = gated(answer);
  visit({ [SUBMIT]: handler, ...routes }, "#summary");
  await on(m.intake_step_summary());
  press(m.intake_submit());
  await settle();
  await speak("en");
  await on(m.intake_step_summary());
  open();
  await settle();
}

describe("a refusal after a change of language", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it.each<[string, Handler, readonly (() => string)[]]>([
    ["too many requests", refuse(429, "too_many_intakes"), [m.intake_step_summary, m.intake_error_too_many]],
    ["no answer", offline, [m.intake_step_summary, m.intake_error_failed]],
    ["a field", refuse(422, "invalid_phone"), [m.intake_step_contact, m.intake_phone_error]],
    [
      "the studio's no",
      refuse(422, "declined_cover_up"),
      [(): string => m.intake_declined_title({ studio: STUDIO_NAME }), m.intake_declined_cover_up],
    ],
  ])("is said in the new language, where it belongs: %s", async (_name, answer, words) => {
    expect.assertions(1);

    keepDraft();
    await answerLate(answer);
    const page = document.body.textContent;

    expect(words.map((word) => word()).filter((text) => !page.includes(text))).toStrictEqual([]);
  });

  it("asks for the images of a session that ended, and starts another", async () => {
    expect.assertions(3);

    const draft: Partial<IntakeDraft> = { token: "old", references: ["m1"] };
    keepDraft(draft);
    await answerLate(refuse(401, "intake_session_invalid"));
    await on(m.intake_step_idea());

    expect(screen.getByText(m.intake_refs_lost())).toBeDefined();
    expect(readDraft("demo").token).toBeUndefined();
    expect(readDraft("demo").references).toStrictEqual([]);
  });

  it("asks for the contact when the personal link stopped working", async () => {
    expect.assertions(2);

    keepDraft({ name: "", phone: "" });
    await answerLate(refuse(422, "contact_required"), { [VISITOR]: KNOWN });
    await on(m.intake_step_contact());

    expect(screen.getByText(m.intake_known_gone())).toBeDefined();
    expect(screen.getByLabelText(m.intake_phone_label())).toBeDefined();
  });

  it("waits for the page when it is still opening again", async () => {
    expect.assertions(2);

    const { handler, open } = gated(refuse(429, "too_many_intakes"));
    const reopened = gated(rules());
    let opened = rules();
    keepDraft();
    visit({ [SUBMIT]: handler, [INTAKE]: (request) => opened(request) }, "#summary");
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await settle();
    opened = reopened.handler;
    await speak("en");
    open();
    await settle();

    expect(screen.queryByRole("heading", { level: 1 })).toBeNull();

    reopened.open();
    await settle();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_too_many());
  });
});
