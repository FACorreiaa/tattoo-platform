import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, onceThen } from "@/testing/stubApi.ts";

import { EMPTY_DRAFT, readDraft, writeDraft } from "./draftStorage.ts";
import { add, image, open, SESSIONS, stubPreviews, uploads, UPLOADS, working } from "./uploadsHarness.ts";

describe("the images when their session is over", () => {
  beforeEach(() => {
    stubPreviews();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it.each([
    ["the session ended", 401, "intake_session_invalid", (): string => m.intake_refs_lost()],
    ["the session has no upload left", 429, "too_many_uploads", (): string => m.intake_refs_spent()],
  ])(
    "starts over when %s: the images go, it says so, and the next one has a new session",
    async (...[, status, code, text]) => {
      expect.assertions(5);

      writeDraft("demo", { ...EMPTY_DRAFT, id: "d1", idea: "Uma andorinha", token: "old", references: ["m0"] });
      const refuse = json(status, { code, message: "x" });
      const form = open({ ...working(), [UPLOADS]: onceThen(refuse, uploads("m1")) });
      await add(form, image());

      expect(form.uploads()).toMatchObject({ items: [], lost: text() });
      expect(readDraft("demo")).toStrictEqual({ ...EMPTY_DRAFT, id: "d1", idea: "Uma andorinha" });

      await add(form, image());

      expect(form.uploads().lost).toBeUndefined();
      expect(readDraft("demo")).toMatchObject({ token: "tok", references: ["m1"] });
      expect(form.seen.filter(({ key }) => key === SESSIONS)).toHaveLength(1);
    },
  );

  it("starts over once when several images find the session gone", async () => {
    expect.assertions(3);

    writeDraft("demo", { ...EMPTY_DRAFT, token: "old" });
    const form = open({ ...working(), [UPLOADS]: json(401, { code: "intake_session_invalid", message: "x" }) });
    await add(form, image("1.jpg"), image("2.jpg"), image("3.jpg"));

    expect(form.uploads().items).toHaveLength(0);
    expect(form.uploads().lost).toBe(m.intake_refs_lost());
    expect(form.seen.filter(({ key }) => key === SESSIONS)).toHaveLength(0);
  });
});
