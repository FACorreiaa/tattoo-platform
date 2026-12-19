import { isRefusal } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Media, MediaKind, MediaSource } from "./portfolioQueries.ts";
import {
  ACCEPTED_TYPES,
  completeUpload,
  createUpload,
  FAILURE_REASONS,
  fetchMedia,
  MAX_BYTES,
  portfolioFailureMessage,
} from "./portfolioQueries.ts";

/** Polls `getMedia` this often while the variants are being made. */
const POLL_MS = 1500;
/** Stops polling after this long and offers to look again (ruling T19): never to process again. */
const STOP_AFTER_MS = 120_000;
const PERCENT = 100;
const OK_FIRST = 200;
const OK_LAST = 299;

/**
 * Where an image stands: `uploading` (its file on its way, with a percent), `processing` (the variants
 * being made), `ready`, `failed` (with the reason in words), or `stalled` (still processing when polling
 * stopped after two minutes; looking again is the only thing to do).
 */
type UploadState = "uploading" | "processing" | "ready" | "failed" | "stalled";

interface UploadItem {
  /** Stable across moves: the media id for an image that already had one, a local id for a new file. */
  id: string;
  /** Once the API has made the media. */
  mediaId?: string | undefined;
  /** The picked file's name, to say which one a refusal is about. Never used as alt text. */
  fileName?: string | undefined;
  /** A local preview of the picked file until the variants are ready. */
  preview?: string | undefined;
  state: UploadState;
  /** 0 to 100 while uploading. */
  progress: number;
  /** Why it failed, in words. */
  error?: string | undefined;
  /** The console URLs of the variants, smallest first; empty until ready. */
  sources: readonly MediaSource[];
  width?: number | undefined;
  height?: number | undefined;
}

type ItemPatch = Partial<UploadItem>;

/** Sends a file to the presigned URL with only the headers the API asked for, reporting the percent sent. */
type PutFile = (put: {
  url: string;
  headers: Readonly<Record<string, string>>;
  file: File;
  onProgress: (percent: number) => void;
  signal: AbortSignal;
}) => Promise<void>;

/** What one upload needs besides its file: where it is reported, and how the file travels. */
interface SendContext {
  kind: MediaKind;
  put: PutFile;
  signal: AbortSignal;
  /** Applies a change to the item; ignored once the upload is stopped. */
  report: (patch: ItemPatch) => void;
}

/**
 * The PUT, through `XMLHttpRequest`: `fetch` cannot report how much of a request body has been sent.
 * Only `headers` go with it, and no cookies: in production the URL is the blob store's, not ours.
 */
const putWithProgress: PutFile = async ({ url, headers, file, onProgress, signal }) => {
  // oxlint-disable-next-line promise/avoid-new -- XMLHttpRequest has events, not promises
  await new Promise<void>((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.open("PUT", url);
    for (const [name, value] of Object.entries(headers)) {
      request.setRequestHeader(name, value);
    }
    request.upload.addEventListener("progress", (event) => {
      if (event.lengthComputable && event.total > 0) {
        onProgress(Math.round((event.loaded / event.total) * PERCENT));
      }
    });
    request.addEventListener("load", () => {
      if (request.status >= OK_FIRST && request.status <= OK_LAST) {
        resolve();
      } else {
        reject(new Error(`the upload PUT answered ${request.status}`));
      }
    });
    request.addEventListener("error", () => {
      reject(new Error("the upload PUT did not reach the server"));
    });
    request.addEventListener("abort", () => {
      reject(new DOMException("the upload was cancelled", "AbortError"));
    });
    signal.addEventListener("abort", () => {
      request.abort();
    });
    request.send(file);
  });
};

/** Waits `ms`, or less when `signal` aborts. */
async function sleep(ms: number, signal: AbortSignal): Promise<void> {
  // oxlint-disable-next-line promise/avoid-new -- the one way to wait on a timer
  await new Promise<void>((resolve) => {
    const timer = setTimeout(resolve, ms);
    signal.addEventListener("abort", () => {
      clearTimeout(timer);
      resolve();
    });
  });
}

/** What the browser can refuse before asking: the API's own type and size rules, in its words. */
function refusalOf(file: File): string | undefined {
  if (!ACCEPTED_TYPES.includes(file.type)) {
    return m.media_error_type();
  }
  if (file.size === 0 || file.size > MAX_BYTES) {
    return m.media_error_size();
  }
  return undefined;
}

function isSettled(media: Media): boolean {
  return media.state === "ready" || media.state === "failed";
}

/** The parts of an item a media's state settles: ready with its variants, failed with why, or still processing. */
function fromMedia(media: Media): ItemPatch {
  if (media.state === "ready") {
    return { state: "ready", sources: media.sources, width: media.width, height: media.height, preview: undefined };
  }
  if (media.state === "failed") {
    const say = FAILURE_REASONS[media.failureReason ?? "processing_failed"];
    return { state: "failed", error: say() };
  }
  return { state: "processing" };
}

/** One look at the media: its settled state, a refusal as a failure, or undefined while it is still processing. */
async function lookOnce(mediaId: string): Promise<ItemPatch | undefined> {
  try {
    const media = await fetchMedia(mediaId);
    return isSettled(media) ? fromMedia(media) : undefined;
  } catch (error) {
    // A lost connection or a server error is not an answer: the next look may get one.
    return isRefusal(error)
      ? { state: "failed", error: portfolioFailureMessage(error, m.media_failed_processing) }
      : undefined;
  }
}

/**
 * Looks every 1.5 s (at once when `waitFirst` is false) until the media settles, and says `stalled` after
 * two minutes. Undefined when `signal` stopped it first.
 */
async function pollUntilSettled(
  mediaId: string,
  signal: AbortSignal,
  waitFirst: boolean,
): Promise<ItemPatch | undefined> {
  const started = Date.now();
  for (let wait = waitFirst; !signal.aborted; wait = true) {
    if (wait) {
      // oxlint-disable-next-line no-await-in-loop -- one look after another, never two at once
      await sleep(POLL_MS, signal);
    }
    // oxlint-disable-next-line no-await-in-loop -- as above
    const settled = signal.aborted ? undefined : await lookOnce(mediaId);
    if (settled !== undefined) {
      return settled;
    }
    if (Date.now() - started >= STOP_AFTER_MS) {
      return { state: "stalled" };
    }
  }
  return undefined;
}

/**
 * One file's way: `createMediaUpload`, the PUT with its `uploadHeaders`, `completeMediaUpload`, then
 * polling until the variants are ready or failed. Each step is reported as it happens. A refusal throws.
 */
async function sendFile(file: File, { kind, put, signal, report }: SendContext): Promise<void> {
  const created = await createUpload(kind, file);
  // Stopped meanwhile (the image was removed): nothing more is sent.
  signal.throwIfAborted();
  report({ mediaId: created.mediaId });
  await put({
    url: created.uploadUrl,
    headers: created.uploadHeaders,
    file,
    signal,
    onProgress: (progress) => {
      report({ progress });
    },
  });
  report({ progress: PERCENT });
  signal.throwIfAborted();
  const media = await completeUpload(created.mediaId);
  report(fromMedia(media));
  if (!isSettled(media)) {
    const settled = await pollUntilSettled(created.mediaId, signal, true);
    if (settled !== undefined) {
      report(settled);
    }
  }
}

function previewOf(file: File): string | undefined {
  return typeof URL.createObjectURL === "function" ? URL.createObjectURL(file) : undefined;
}

function revoke(preview: string | undefined): void {
  if (preview !== undefined && typeof URL.revokeObjectURL === "function") {
    URL.revokeObjectURL(preview);
  }
}

let localIds = 0;

/** A new file's item: uploading with a preview, or failed at once with the browser's refusal. */
function newItem(file: File, refusal: string | undefined): UploadItem {
  localIds += 1;
  const base = { id: `upload-${localIds}`, fileName: file.name, progress: 0, sources: [] };
  return refusal === undefined
    ? { ...base, state: "uploading", preview: previewOf(file) }
    : { ...base, state: "failed", error: refusal };
}

/** What adding files does to the list: the new list, the uploads to start, and the items it replaced. */
interface AddPlan {
  items: readonly UploadItem[];
  started: readonly { item: UploadItem; file: File }[];
  dropped: readonly UploadItem[];
}

/**
 * Adds `files` to `current`. A single image (a logo, a cover: `max` 1) is replaced by the first file; a
 * post keeps what it has, and a file past `max` is refused in the API's words, as one the browser can
 * already tell is the wrong type or size.
 */
function planAdd(files: readonly File[], current: readonly UploadItem[], max: number | undefined): AddPlan {
  // No file is not "replace with nothing": a saved logo or cover would be cleared at the next save.
  if (files.length === 0) {
    return { items: current, started: [], dropped: [] };
  }
  const single = max === 1;
  const kept = single ? [] : current;
  const room = (max ?? Number.POSITIVE_INFINITY) - kept.filter((item) => item.state !== "failed").length;
  const fresh = (single ? files.slice(0, 1) : files).map((file, index) => ({
    file,
    item: newItem(file, index < room ? refusalOf(file) : m.post_error_media_count()),
  }));
  return {
    items: [...kept, ...fresh.map(({ item }) => item)],
    started: fresh.filter(({ item }) => item.state === "uploading"),
    dropped: single ? current : [],
  };
}

export type { AddPlan, ItemPatch, PutFile, SendContext, UploadItem, UploadState };
export { planAdd, POLL_MS, pollUntilSettled, putWithProgress, revoke, sendFile, STOP_AFTER_MS };
