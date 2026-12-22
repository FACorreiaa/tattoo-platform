import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Routes } from "@/testing/stubApi.ts";

import type { IntakeDraft } from "./draftStorage.ts";
import { EMPTY_DRAFT, readDraft, writeDraft } from "./draftStorage.ts";
import { keepDraft, on, refuse, settle, STUDIO_NAME, visit } from "./intakeHarness.ts";
import { add, complete, image, open, stubPreviews, UPLOADS, working } from "./uploadsHarness.ts";

// The visitor sent the intake, got no answer, and adds an image: the session is gone with the lead it stored.

const HOUR_MS = 3_600_000;
const GONE = refuse(401, "intake_session_invalid");

function unanswered(hoursLeft: number): Partial<IntakeDraft> {
  return { token: "tok", expiresAt: new Date(Date.now() + hoursLeft * HOUR_MS).toISOString(), unanswered: true };
}

/** Adds `count` images on the first step, to an API whose session is gone. */
async function addImages(count: number): Promise<void> {
  visit({ [UPLOADS]: GONE }, "#idea");
  await on(m.intake_step_idea());
  const files = Array.from({ length: count }, (_none, index) => image(`${index}.jpg`));
  fireEvent.change(screen.getByLabelText(m.intake_refs_add()), { target: { files } });
  await settle();
}

describe("an image added to an intake that had arrived", () => {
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

  it.each([
    [1, (): string => m.intake_sent_missed_one()],
    [3, (): string => m.intake_sent_missed_other({ count: "3" })],
  ])("says once that the studio has the request, without the %i just added", async (count, missed) => {
    expect.assertions(5);

    keepDraft(unanswered(48));
    await addImages(count);
    const heading = await on(m.intake_sent_title());

    expect(document.activeElement).toBe(heading);
    expect(screen.getAllByText(m.intake_sent_already({ studio: STUDIO_NAME }))).toHaveLength(1);
    expect(screen.getAllByText(missed())).toHaveLength(1);
    expect(screen.queryByText(m.intake_refs_lost())).toBeNull();
    expect(readDraft("demo")).toStrictEqual(EMPTY_DRAFT);
  });

  it.each<[string, Partial<IntakeDraft>]>([
    ["the session had reached its end", unanswered(-1)],
    ["it may have, by a clock a day slow", unanswered(23)],
    ["no submit went unanswered", { ...unanswered(48), unanswered: undefined }],
  ])("starts over when %s", async (_name, patch) => {
    expect.assertions(4);

    keepDraft(patch);
    await addImages(1);

    expect(screen.queryByText(m.intake_sent_already({ studio: STUDIO_NAME }))).toBeNull();
    expect(screen.getByText(m.intake_refs_lost())).toBeDefined();
    expect(readDraft("demo").idea).toBe("Uma andorinha em voo.");
    expect(readDraft("demo").token).toBeUndefined();
  });

  it.each<[string, Routes]>([
    ["starting", { [UPLOADS]: GONE }],
    ["ending", { [complete("m1")]: GONE }],
  ])("is found out by an upload %s, and only the images that did not go are counted", async (_name, routes) => {
    expect.assertions(4);

    writeDraft("demo", { ...EMPTY_DRAFT, ...unanswered(48), references: ["m0"] });
    const form = open({ ...working(), ...routes });
    await add(form, image());

    expect(form.uploads().items).toHaveLength(0);
    expect(form.missed).toStrictEqual([1]);
    expect(form.uploads().lost).toBeUndefined();
    expect(readDraft("demo")).toStrictEqual(EMPTY_DRAFT);
  });
});
