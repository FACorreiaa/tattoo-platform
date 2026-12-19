import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import type { PutFile, UploadItem } from "./useUpload.ts";
import { POLL_MS, STOP_AFTER_MS, useUpload } from "./useUpload.ts";

const MEDIA_ID = "5b0c7a43-3f0e-4d1e-9a52-0d9a3c1b6e01";
const UPLOAD = {
  mediaId: MEDIA_ID,
  uploadUrl: "https://blobs.test/put/abc",
  uploadHeaders: { "Content-Type": "image/jpeg" },
  expiresAt: "2026-12-17T12:15:00Z",
};
const PROCESSING = { id: MEDIA_ID, kind: "post", state: "processing", sources: [] };
const SOURCES = [{ box: 400, width: 400, height: 300, url: `/api/media/${MEDIA_ID}/400.jpg` }];
const READY = { id: MEDIA_ID, kind: "post", state: "ready", width: 1600, height: 1200, sources: SOURCES };
const MIB = 1024 * 1024;

function jpeg(name = "rosa.jpg", type = "image/jpeg"): File {
  return new File([new Uint8Array([255, 216, 255])], name, { type });
}

/** Runs the timers `ms` ahead and lets every answer that was waiting on them arrive. */
async function advance(ms: number): Promise<void> {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

function only(items: readonly UploadItem[]): UploadItem {
  const [item] = items;
  if (item === undefined || items.length !== 1) {
    throw new Error(`expected one item, got ${items.length}`);
  }
  return item;
}

/** A PUT that reports the progress it is told to, then succeeds. */
function putReporting(...percents: number[]): PutFile {
  return vi.fn<PutFile>(async ({ onProgress }) => {
    for (const percent of percents) {
      onProgress(percent);
    }
    await Promise.resolve();
  });
}

describe(useUpload, () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("reports the percent sent, and sends the file to the upload URL with only its headers", async () => {
    expect.assertions(3);

    const seen = stubApi({ "POST /media/uploads": json(201, UPLOAD) });
    const put = vi.fn<PutFile>(async ({ onProgress }) => {
      onProgress(45);
      // A PUT that never finishes: the item stays uploading.
      // Waits on a faked timer that the test never runs: the PUT never finishes.
      await pause(STOP_AFTER_MS);
    });
    const { result } = renderHook(() => useUpload("post", { put }));

    act(() => {
      result.current.add([jpeg()]);
    });
    await advance(0);

    expect(only(result.current.items)).toMatchObject({ state: "uploading", progress: 45 });
    expect(put).toHaveBeenCalledWith(expect.objectContaining({ url: UPLOAD.uploadUrl, headers: UPLOAD.uploadHeaders }));
    expect(seen[0]?.body).toStrictEqual({ kind: "post", contentType: "image/jpeg", bytes: 3 });
  });

  it("completes the upload and polls the media every 1.5 s until its variants are ready", async () => {
    expect.assertions(4);

    const seen = stubApi({
      "POST /media/uploads": json(201, UPLOAD),
      [`POST /media/${MEDIA_ID}/complete`]: json(202, PROCESSING),
      [`GET /media/${MEDIA_ID}`]: onceThen(json(200, PROCESSING), json(200, READY)),
    });
    const { result } = renderHook(() => useUpload("post", { put: putReporting(100) }));

    act(() => {
      result.current.add([jpeg()]);
    });
    await advance(0);

    expect(only(result.current.items)).toMatchObject({ state: "processing", mediaId: MEDIA_ID });

    await advance(POLL_MS);

    expect(only(result.current.items).state).toBe("processing");

    await advance(POLL_MS);

    expect(only(result.current.items)).toMatchObject({ state: "ready", sources: SOURCES, width: 1600 });
    expect(seen.map(({ key }) => key)).toStrictEqual([
      "POST /media/uploads",
      `POST /media/${MEDIA_ID}/complete`,
      `GET /media/${MEDIA_ID}`,
      `GET /media/${MEDIA_ID}`,
    ]);
  });

  it("refuses a file over 20 MiB, or of another type, before any request, in the API's words", async () => {
    expect.assertions(3);

    const seen = stubApi({});
    const put = putReporting();
    const { result } = renderHook(() => useUpload("post", { put }));
    const huge = jpeg("grande.jpg");
    Object.defineProperty(huge, "size", { value: 21 * MIB });

    act(() => {
      result.current.add([huge, jpeg("foto.heic", "image/heic")]);
    });
    await advance(0);

    expect(result.current.items.map(({ state, error }) => ({ state, error }))).toStrictEqual([
      { state: "failed", error: m.media_error_size() },
      { state: "failed", error: m.media_error_type() },
    ]);
    expect(seen).toHaveLength(0);
    expect(put).not.toHaveBeenCalled();
  });

  it("shows why a media failed", async () => {
    expect.assertions(1);

    stubApi({
      "POST /media/uploads": json(201, UPLOAD),
      [`POST /media/${MEDIA_ID}/complete`]: json(202, PROCESSING),
      [`GET /media/${MEDIA_ID}`]: json(200, { ...PROCESSING, state: "failed", failureReason: "unsupported" }),
    });
    const { result } = renderHook(() => useUpload("post", { put: putReporting(100) }));

    act(() => {
      result.current.add([jpeg()]);
    });
    await advance(POLL_MS);

    expect(only(result.current.items)).toMatchObject({ state: "failed", error: m.media_failed_unsupported() });
  });

  it("stops polling after two minutes, and its button only polls again: never a new upload or complete", async () => {
    expect.assertions(4);

    let media: Handler = json(200, PROCESSING);
    const seen = stubApi({
      "POST /media/uploads": json(201, UPLOAD),
      [`POST /media/${MEDIA_ID}/complete`]: json(202, PROCESSING),
      [`GET /media/${MEDIA_ID}`]: (request) => media(request),
    });
    const { result } = renderHook(() => useUpload("post", { put: putReporting(100) }));

    act(() => {
      result.current.add([jpeg()]);
    });
    await advance(STOP_AFTER_MS + POLL_MS);

    expect(only(result.current.items).state).toBe("stalled");

    const polls = seen.length;
    await advance(POLL_MS * 4);

    expect(seen).toHaveLength(polls);

    media = json(200, READY);
    act(() => {
      result.current.pollAgain(only(result.current.items).id);
    });
    await advance(0);

    expect(only(result.current.items).state).toBe("ready");
    expect(seen.slice(polls).map(({ key }) => key)).toStrictEqual([`GET /media/${MEDIA_ID}`]);
  });

  it("says uploads are unavailable when the server has no blob store, and keeps no item", async () => {
    expect.assertions(3);

    stubApi({ "POST /media/uploads": json(503, { code: "uploads_unavailable", message: "x" }) });
    const put = putReporting();
    const { result } = renderHook(() => useUpload("cover", { put }));

    act(() => {
      result.current.add([jpeg()]);
    });
    await advance(0);

    expect(result.current.unavailable).toBe(true);
    expect(result.current.items).toHaveLength(0);
    expect(put).not.toHaveBeenCalled();
  });

  it("resumes polling an image that was still processing when the post was opened", async () => {
    expect.assertions(2);

    const seen = stubApi({ [`GET /media/${MEDIA_ID}`]: json(200, READY) });
    const initial: UploadItem[] = [
      { id: MEDIA_ID, mediaId: MEDIA_ID, state: "processing", progress: 100, sources: [] },
    ];
    const { result } = renderHook(() => useUpload("post", { initial, put: putReporting() }));

    await advance(POLL_MS);

    expect(only(result.current.items).state).toBe("ready");
    expect(seen.map(({ key }) => key)).toStrictEqual([`GET /media/${MEDIA_ID}`]);
  });

  it("moves an item and removes another", async () => {
    expect.assertions(2);

    stubApi({});
    const ids = ["a", "b", "c"];
    const initial = ids.map((id): UploadItem => ({ id, mediaId: id, state: "ready", progress: 100, sources: [] }));
    const { result } = renderHook(() => useUpload("post", { initial, put: putReporting() }));

    act(() => {
      result.current.move("c", 0);
    });

    expect(result.current.items.map(({ id }) => id)).toStrictEqual(["c", "a", "b"]);

    act(() => {
      result.current.remove("a");
    });
    await advance(0);

    expect(result.current.items.map(({ id }) => id)).toStrictEqual(["c", "b"]);
  });

  it("replaces the one image of a logo or cover with the next file", async () => {
    expect.assertions(1);

    stubApi({
      "POST /media/uploads": json(201, UPLOAD),
      [`POST /media/${MEDIA_ID}/complete`]: json(202, READY),
    });
    const initial: UploadItem[] = [{ id: "old", mediaId: "old", state: "ready", progress: 100, sources: [] }];
    const { result } = renderHook(() => useUpload("cover", { initial, max: 1, put: putReporting(100) }));

    act(() => {
      result.current.add([jpeg()]);
    });
    await advance(0);

    expect(only(result.current.items)).toMatchObject({ mediaId: MEDIA_ID, state: "ready" });
  });

  it("keeps a saved logo or cover when no file comes back from the picker", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    const initial: UploadItem[] = [{ id: "old", mediaId: "old", state: "ready", progress: 100, sources: [] }];
    const { result } = renderHook(() => useUpload("cover", { initial, max: 1, put: putReporting() }));

    act(() => {
      result.current.add([]);
    });
    await advance(0);

    expect(only(result.current.items)).toMatchObject({ mediaId: "old", state: "ready" });
    expect(seen).toHaveLength(0);
  });

  it("never loses what a running upload reported when more files are added in the same tick", async () => {
    expect.assertions(2);

    stubApi({
      "POST /media/uploads": json(201, UPLOAD),
      [`POST /media/${MEDIA_ID}/complete`]: json(202, READY),
    });
    const { result } = renderHook(() => useUpload("post", { put: putReporting(100) }));

    // One act: the first upload reports its media id and becomes ready, and the second add comes before
    // any render, so nothing has been mirrored for `add` to read.
    await act(async () => {
      result.current.add([jpeg("a.jpg")]);
      await vi.advanceTimersByTimeAsync(0);
      result.current.add([jpeg("b.heic", "image/heic")]);
    });

    expect(result.current.items[0]).toMatchObject({ fileName: "a.jpg", state: "ready", mediaId: MEDIA_ID });
    expect(result.current.items[1]).toMatchObject({ fileName: "b.heic", state: "failed" });
  });
});
