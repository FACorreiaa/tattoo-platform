import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { PutFile } from "@/lib/storePut.ts";
import { m } from "@/paraglide/messages.js";
import { json, pause } from "@/testing/stubApi.ts";

import { EMPTY_DRAFT, readDraft, writeDraft } from "./draftStorage.ts";
import {
  add,
  complete,
  image,
  letGoOf,
  MIB,
  open,
  PREVIEW,
  SESSIONS,
  settle,
  SETTLE_MS,
  stubPreviews,
  uploads,
  UPLOADS,
  working,
} from "./uploadsHarness.ts";
import { useReferenceUploads } from "./useReferenceUploads.ts";

describe(useReferenceUploads, () => {
  beforeEach(() => {
    stubPreviews();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it("sends each image through one session, with its local preview, and keeps only its id", async () => {
    expect.assertions(4);

    const form = open(working());
    await add(form, image("a.jpg"), image("b.jpg"));

    expect(form.uploads().items).toMatchObject([
      { state: "sent", mediaId: "m1", preview: PREVIEW },
      { state: "sent", mediaId: "m2", preview: PREVIEW },
    ]);
    expect(form.seen.map(({ key }) => key).toSorted()).toStrictEqual(
      [SESSIONS, UPLOADS, UPLOADS, complete("m1"), complete("m2")].toSorted(),
    );
    expect(readDraft("demo").references).toStrictEqual(["m1", "m2"]);
    expect(localStorage.getItem("tp-intake:demo")).not.toMatch(/data:|blob:|a\.jpg/u);
  });

  it("sends the file with the headers the API asked for, and reports the percent", async () => {
    expect.assertions(3);

    const put = vi.fn<PutFile>(async ({ onProgress }) => {
      onProgress(45);
      await pause(SETTLE_MS * 10);
    });
    const form = open(working(), put);
    const file = image();
    await add(form, file);

    expect(form.uploads().items).toMatchObject([{ state: "uploading", progress: 45 }]);
    expect(put).toHaveBeenCalledWith(
      expect.objectContaining({ url: "https://blobs.test/put", headers: { "Content-Type": "image/jpeg" }, file }),
    );
    expect(form.seen.find(({ key }) => key === UPLOADS)?.body).toStrictEqual({
      kind: "reference",
      contentType: "image/jpeg",
      bytes: 3,
    });
  });

  it("refuses a fourth file, and sends the three that fit", async () => {
    expect.assertions(3);

    const form = open(working());
    await add(form, image("1.jpg"), image("2.jpg"), image("3.jpg"), image("4.jpg"));

    expect(form.uploads().items).toHaveLength(3);
    expect(form.uploads().refusal).toBe(m.intake_refs_error_count({ max: "3" }));
    expect(form.seen.filter(({ key }) => key === UPLOADS)).toHaveLength(3);
  });

  it("swaps one of three images, in the same session, and keeps the other two", async () => {
    expect.assertions(4);

    const form = open({
      ...working(),
      [UPLOADS]: uploads("m1", "m2", "m3", "m4"),
      [complete("m4")]: json(202, { state: "processing" }),
    });
    await add(form, image("1.jpg"), image("2.jpg"), image("3.jpg"));
    await letGoOf(form, 1);
    await add(form, image("4.jpg"));

    expect(form.uploads().items.map(({ mediaId }) => mediaId)).toStrictEqual(["m1", "m3", "m4"]);
    expect(form.uploads().refusal).toBeUndefined();
    expect(readDraft("demo").references).toStrictEqual(["m1", "m3", "m4"]);
    expect(form.seen.filter(({ key }) => key === SESSIONS)).toHaveLength(1);
  });

  it.each([
    ["an 11 MiB file", image("a.jpg", "image/jpeg", 11 * MIB), (): string => m.intake_refs_error_size()],
    ["an empty file", image("a.jpg", "image/jpeg", 0), (): string => m.intake_refs_error_size()],
    ["a PDF", image("a.pdf", "application/pdf"), (): string => m.media_error_type()],
  ])("refuses %s before any request", async (_name, file, text) => {
    expect.assertions(3);

    const form = open(working());
    await add(form, file);

    expect(form.uploads().refusal).toBe(text());
    expect(form.uploads().items).toHaveLength(0);
    expect(form.seen).toHaveLength(0);
  });

  it("takes a file of exactly 10 MiB", async () => {
    expect.assertions(1);

    const form = open(working());
    await add(form, image("a.jpg", "image/jpeg", 10 * MIB));

    expect(form.uploads().items).toMatchObject([{ state: "sent" }]);
  });

  it("shows the images of an earlier visit without a preview, and lets go of one", async () => {
    expect.assertions(3);

    writeDraft("demo", { ...EMPTY_DRAFT, token: "tok", references: ["m1", "m2"] });
    const form = open(working());

    expect(form.uploads().items).toMatchObject([
      { state: "sent", mediaId: "m1" },
      { state: "sent", mediaId: "m2" },
    ]);
    expect(form.uploads().items.map(({ preview }) => preview)).toStrictEqual([undefined, undefined]);

    await letGoOf(form, 0);

    expect(readDraft("demo").references).toStrictEqual(["m2"]);
  });

  it("says an image did not arrive, and leaves it out of the draft", async () => {
    expect.assertions(2);

    const form = open(
      working(),
      vi.fn<PutFile>(() => Promise.reject(new Error("offline"))),
    );
    await add(form, image());

    expect(form.uploads().items).toMatchObject([{ state: "failed", error: m.intake_refs_error_send() }]);
    expect(readDraft("demo").references).toStrictEqual([]);
  });

  it("says once that images cannot be sent when the studio's server has nowhere to put them", async () => {
    expect.assertions(2);

    const form = open({ ...working(), [UPLOADS]: json(503, { code: "uploads_unavailable", message: "x" }) });
    await add(form, image());

    expect(form.uploads().unavailable).toBe(true);
    expect(form.uploads().items).toHaveLength(0);
  });

  it.each([
    ["too_many_sessions", 429, SESSIONS, (): string => m.intake_error_too_many()],
    ["invalid_media_type", 422, UPLOADS, (): string => m.media_error_type()],
    ["invalid_media_size", 422, UPLOADS, (): string => m.intake_refs_error_size()],
    ["upload_incomplete", 422, complete("m1"), (): string => m.media_error_upload()],
    ["media_not_found", 404, complete("m1"), (): string => m.intake_refs_error_send()],
  ])("puts the API's %s on the image, in words", async (...[code, status, route, text]) => {
    expect.assertions(1);

    const form = open({ ...working(), [route]: json(status, { code, message: "x" }) });
    await add(form, image());

    expect(form.uploads().items).toMatchObject([{ state: "failed", error: text() }]);
  });

  it("stops an upload that is removed on its way, and lets go of its preview", async () => {
    expect.assertions(4);

    const revoked = stubPreviews();
    const signals: AbortSignal[] = [];
    const put = vi.fn<PutFile>(async ({ signal }) => {
      signals.push(signal);
      await pause(SETTLE_MS * 2);
    });
    const form = open(working(), put);
    await add(form, image());
    await letGoOf(form, 0);
    await settle();

    expect(signals[0]?.aborted).toBe(true);
    expect(form.uploads().items).toHaveLength(0);
    expect(form.seen.some(({ key }) => key === complete("m1"))).toBe(false);
    expect(revoked).toStrictEqual([PREVIEW]);
  });

  it("stops everything when the page is left", async () => {
    expect.assertions(1);

    const signals: AbortSignal[] = [];
    const put = vi.fn<PutFile>(async ({ signal }) => {
      signals.push(signal);
      await pause(SETTLE_MS * 2);
    });
    const form = open(working(), put);
    await add(form, image());
    form.leave();

    expect(signals[0]?.aborted).toBe(true);
  });
});
