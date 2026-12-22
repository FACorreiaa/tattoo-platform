import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { held } from "@/testing/stubApi.ts";

import { readDraft } from "./draftStorage.ts";
import { keepDraft, on, press, refuse, SESSIONS, settle, speak, STUDIO_NAME, SUBMIT, visit } from "./intakeHarness.ts";
import { image, stubPreviews, UPLOADS } from "./uploadsHarness.ts";

// Another language remounts the whole page: nothing the visitor did may go with it unsaid.

const HOUR_MS = 3_600_000;

async function addImages(...files: File[]): Promise<void> {
  fireEvent.change(screen.getByLabelText(m.intake_refs_add()), { target: { files } });
  await settle();
}

describe("a change of language", () => {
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

  it("keeps the confirmation, with what was sent", async () => {
    expect.assertions(4);

    keepDraft({ references: ["m1"] });
    visit({}, "#summary");
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await on(m.intake_sent_title());
    await speak("en");

    await expect(on(m.intake_sent_title())).resolves.toBeDefined();
    expect(screen.getByText(m.intake_sent_body({ studio: STUDIO_NAME }))).toBeDefined();
    expect(screen.getByText("Uma andorinha em voo.")).toBeDefined();
    expect(screen.getByText(m.intake_refs_name({ number: "1" }))).toBeDefined();
  });

  it("keeps the confirmation of a request that had arrived", async () => {
    expect.assertions(2);

    const expiresAt = new Date(Date.now() + 48 * HOUR_MS).toISOString();
    keepDraft({ token: "tok", expiresAt, unanswered: true });
    visit({ [UPLOADS]: refuse(401, "intake_session_invalid") });
    await on(m.intake_step_idea());
    await addImages(image());
    await on(m.intake_sent_title());
    await speak("en");

    expect(screen.getByText(m.intake_sent_already({ studio: STUDIO_NAME }))).toBeDefined();
    expect(screen.getByText(m.intake_sent_missed_one())).toBeDefined();
  });

  it.each<[string, File[], () => string]>([
    ["the image", [image()], (): string => m.intake_refs_cut_one()],
    ["the images", [image("1.jpg"), image("2.jpg")], (): string => m.intake_refs_cut_other({ count: "2" })],
  ])("says that %s on the way did not arrive, until another is added", async (_name, files, text) => {
    expect.assertions(5);

    keepDraft();
    visit({ [SESSIONS]: held().handler });
    await on(m.intake_step_idea());
    await addImages(...files);
    await speak("en");
    await on(m.intake_step_idea());

    expect(screen.getByText(text())).toBeDefined();
    expect(screen.queryByRole("progressbar", { name: m.intake_refs_name({ number: "1" }) })).toBeNull();
    expect(readDraft("demo").idea).toBe("Uma andorinha em voo.");

    await addImages(image());

    expect(screen.queryByText(text())).toBeNull();

    expect(readDraft("demo").unsent).toBe(1);
  });

  it("confirms the send it interrupted, whatever an image said about it meanwhile", async () => {
    expect.assertions(4);

    const { handler, release } = held();
    const expiresAt = new Date(Date.now() + 48 * HOUR_MS).toISOString();
    keepDraft({ token: "tok", expiresAt });
    visit({ [SUBMIT]: handler, [UPLOADS]: refuse(401, "intake_session_invalid") }, "#summary");
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await settle();
    await speak("en");
    press(m.intake_edit_step({ step: m.intake_step_idea() }));
    await on(m.intake_step_idea());
    await addImages(image());

    expect(screen.getByText(m.intake_sent_already({ studio: STUDIO_NAME }))).toBeDefined();

    release(Response.json({ replyDays: 2 }, { status: 201 }));
    await settle();

    expect(screen.getByText(m.intake_sent_body({ studio: STUDIO_NAME }))).toBeDefined();
    expect(screen.queryByText(m.intake_sent_already({ studio: STUDIO_NAME }))).toBeNull();
    expect(screen.getByText("Uma andorinha em voo.")).toBeDefined();
  });
});
