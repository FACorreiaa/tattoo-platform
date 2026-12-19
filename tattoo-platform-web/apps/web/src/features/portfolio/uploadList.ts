import { m } from "@/paraglide/messages.js";

import type { ItemPatch, UploadItem } from "./uploadSteps.ts";
import { refusalOf } from "./uploadSteps.ts";

// The upload list's transitions. Each takes the latest list and returns the next, for `setItems`'s
// updater, so a transition can never be written over by one computed from an older list.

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

/** A new item and the file it uploads. */
interface Fresh {
  item: UploadItem;
  file: File;
}

/**
 * The items for `files`, each uploading, or failed at once in the API's words when the browser can already
 * tell: the wrong type or size, or past `max`. A logo or cover (`max` 1) takes only the first file. No file
 * gives no item: "replace with nothing" would clear a saved logo or cover at the next save.
 */
function planAdd(files: readonly File[], current: readonly UploadItem[], max: number | undefined): readonly Fresh[] {
  if (max === 1) {
    return files.slice(0, 1).map((file) => ({ file, item: newItem(file, refusalOf(file)) }));
  }
  const room = (max ?? Number.POSITIVE_INFINITY) - current.filter((item) => item.state !== "failed").length;
  return files.map((file, index) => ({
    file,
    item: newItem(file, index < room ? refusalOf(file) : m.post_error_media_count()),
  }));
}

/**
 * What an add lets go of. A logo or cover keeps its ready image until the new one is ready, so only a new
 * file it was still holding (on its way or failed) goes; a post keeps everything.
 */
function displaced(current: readonly UploadItem[], single: boolean): readonly UploadItem[] {
  return single ? current.filter((item) => item.state !== "ready") : [];
}

/** The list with `fresh` added, as of the latest state: for `setItems`'s updater. */
function withAdded(
  current: readonly UploadItem[],
  fresh: readonly UploadItem[],
  single: boolean,
): readonly UploadItem[] {
  if (fresh.length === 0) {
    return current;
  }
  const gone = new Set(displaced(current, single).map((item) => item.id));
  return [...current.filter((item) => !gone.has(item.id)), ...fresh];
}

/**
 * The list with `patch` applied to the item `id`, as of the latest state: for `setItems`'s updater. Once a
 * logo's or cover's new image is ready it replaces the saved one. An item already gone stays gone.
 */
function withPatch(
  current: readonly UploadItem[],
  id: string,
  { patch, single }: { patch: ItemPatch; single: boolean },
): readonly UploadItem[] {
  if (!current.some((item) => item.id === id)) {
    return current;
  }
  const next = current.map((item) => {
    if (item.id !== id) {
      return item;
    }
    if ("preview" in patch && patch.preview === undefined) {
      revoke(item.preview);
    }
    return { ...item, ...patch };
  });
  return single && patch.state === "ready" ? next.filter((item) => item.id === id) : next;
}

export type { Fresh };
export { displaced, planAdd, revoke, withAdded, withPatch };
