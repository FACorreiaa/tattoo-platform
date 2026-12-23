import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { held, offline } from "@/testing/stubApi.ts";

import {
  keepDraft,
  KNOWN,
  next,
  on,
  press,
  refuse,
  SESSIONS,
  settle,
  SUBMIT,
  visit,
  VISITOR,
} from "./intakeHarness.ts";
import { image, stubPreviews, UPLOADS } from "./uploadsHarness.ts";

// The summary is about two phone screens tall and its buttons are at the end: a failure is only seen if
// focus, and the page with it, goes to what is said about it.

async function send(routes: Routes): Promise<void> {
  visit(routes, "#summary");
  await on(m.intake_step_summary());
  press(m.intake_submit());
  await settle();
}

/** Adds an image the API answers with `upload`, goes on to the summary and presses "Enviar". */
async function sendWithImage(upload: Handler): Promise<void> {
  visit({ [UPLOADS]: upload }, "#idea");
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
  press(m.intake_submit());
  await settle();
}

describe("what stands in the way of sending", () => {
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

  it.each<[string, Routes, () => string]>([
    ["too many requests", { [SUBMIT]: refuse(429, "too_many_intakes") }, m.intake_error_too_many],
    ["too many sessions", { [SESSIONS]: refuse(429, "too_many_sessions") }, m.intake_error_too_many],
    ["a request the studio cannot read", { [SUBMIT]: refuse(400, "invalid_request") }, m.intake_error_request],
    ["a server error", { [SUBMIT]: refuse(500, "internal") }, m.intake_error_failed],
    ["no answer", { [SUBMIT]: offline }, m.intake_error_failed],
    ["a session that ended", { [SUBMIT]: refuse(401, "intake_session_invalid") }, m.intake_error_session],
  ])("has focus on the summary: %s", async (_name, routes, text) => {
    expect.assertions(1);

    keepDraft();
    await send(routes);

    expect(document.activeElement?.textContent).toBe(text());
  });

  it.each<[string, Handler, () => string]>([
    ["an image on its way", held().handler, m.intake_refs_wait],
    ["an image that was not sent", offline, m.intake_refs_failed],
  ])("has focus on the summary: %s", async (_name, upload, text) => {
    expect.assertions(1);

    keepDraft();
    await sendWithImage(upload);

    expect(document.activeElement?.textContent).toBe(text());
  });

  it("has focus again when the visitor presses again", async () => {
    expect.assertions(2);

    keepDraft();
    await send({ [SUBMIT]: refuse(429, "too_many_intakes") });
    screen.getByRole("button", { name: m.intake_submit() }).focus();

    expect(document.activeElement?.textContent).toBe(m.intake_submit());

    press(m.intake_submit());
    await settle();

    expect(document.activeElement?.textContent).toBe(m.intake_error_too_many());
  });

  it("has focus on the contact step when a personal link stopped working", async () => {
    expect.assertions(1);

    keepDraft({ name: "", phone: "" });
    await send({ [VISITOR]: KNOWN, [SUBMIT]: refuse(422, "contact_required") });
    await on(m.intake_step_contact());
    await settle();

    expect(document.activeElement?.textContent).toBe(m.intake_known_gone());
  });
});
