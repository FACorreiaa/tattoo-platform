import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { held, offline } from "@/testing/stubApi.ts";

import { keepDraft, next, on, openAt, PATH, press, settle, SUBMIT, travel, visit } from "./intakeHarness.ts";
import { image, stubPreviews, UPLOADS } from "./uploadsHarness.ts";

function button(name: string): HTMLButtonElement {
  return screen.getByRole<HTMLButtonElement>("button", { name });
}

describe("the summary", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    stubPreviews();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it("holds «Voltar» and «Editar» while the request is on its way, and gives them back when it is refused", async () => {
    expect.assertions(4);

    const { handler, release } = held();
    keepDraft();
    visit({ [SUBMIT]: handler }, "#summary");
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await settle();
    const edit = m.intake_edit_step({ step: m.intake_step_idea() });

    expect(button(m.intake_back()).disabled).toBe(true);
    expect(button(edit).disabled).toBe(true);

    release(Response.json({ code: "too_many_intakes", message: "x" }, { status: 429 }));
    await settle();

    expect(button(m.intake_back()).disabled).toBe(false);
    expect(button(edit).disabled).toBe(false);
  });

  it("takes no image from a visitor who went back while the request is on its way", async () => {
    expect.assertions(2);

    keepDraft({ references: ["m1"] });
    const { history } = openAt(PATH, { [SUBMIT]: held().handler });
    await on(m.intake_step_idea());
    next();
    await on(m.intake_step_placement());
    next();
    await on(m.intake_step_size());
    next();
    await on(m.intake_step_contact());
    next();
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await settle();
    await travel(history, -4);
    await on(m.intake_step_idea());

    expect(screen.getByLabelText<HTMLInputElement>(m.intake_refs_add()).disabled).toBe(true);
    expect(button(m.intake_refs_remove({ number: "1" })).disabled).toBe(true);
  });

  it.each<[string, Handler, () => string]>([
    ["on its way", held().handler, m.intake_refs_sending],
    ["not sent", offline, m.intake_refs_unsent],
  ])("says that an image is %s", async (_name, upload, text) => {
    expect.assertions(2);

    keepDraft({ references: ["m1"] });
    visit({ [UPLOADS]: upload });
    await on(m.intake_step_idea());
    fireEvent.change(screen.getByLabelText(m.intake_refs_add()), { target: { files: [image()] } });
    await settle();
    next();
    await on(m.intake_step_placement());
    next();
    await on(m.intake_step_size());
    next();
    await on(m.intake_step_contact());
    next();
    await on(m.intake_step_summary());
    const [sent, added] = screen.getAllByRole("listitem");

    expect(sent?.textContent).not.toContain(text());
    expect(added?.textContent).toContain(text());
  });
});
