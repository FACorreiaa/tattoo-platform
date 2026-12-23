import { m } from "@/paraglide/messages.js";

/** The API's limits for a visitor's images (`platform/media`), checked here before any request. */
const ACCEPTED_TYPES: readonly string[] = ["image/jpeg", "image/png", "image/webp"];
/** 10 MiB. */
const MAX_BYTES = 10_485_760;
const MAX_REFERENCES = 3;

interface ReferenceItem {
  /** Stable while the image is listed; the media id only exists once the API has made one. */
  id: string;
  /** Once the image is in: what the lead refers to it by. */
  mediaId?: string | undefined;
  /** The local file; absent for an image sent in an earlier visit, whose file is not kept. */
  preview?: string | undefined;
  state: "uploading" | "sent" | "failed";
  /** 0 to 100 while uploading. */
  progress: number;
  /** Why it failed, in words. */
  error?: string | undefined;
}

/** What the browser can refuse before asking: the API's own type and size rules, in its words. */
function refusalOf(file: File): string | undefined {
  if (!ACCEPTED_TYPES.includes(file.type)) {
    return m.media_error_type();
  }
  return file.size === 0 || file.size > MAX_BYTES ? m.intake_refs_error_size() : undefined;
}

/** Which of `files` are sent when there is room for `room` more, and why the first of the others is not. */
function planAdd(files: readonly File[], room: number): { accepted: readonly File[]; refusal: string | undefined } {
  const fine = files.filter((file) => refusalOf(file) === undefined);
  const refused = files.map((file) => refusalOf(file)).find((reason) => reason !== undefined);
  return {
    accepted: fine.slice(0, room),
    refusal: fine.length > room ? m.intake_refs_error_count({ max: String(MAX_REFERENCES) }) : refused,
  };
}

/** The images an earlier visit sent, by their ids. */
function keptItems(mediaIds: readonly string[]): readonly ReferenceItem[] {
  return mediaIds.map((mediaId) => ({ id: mediaId, mediaId, state: "sent", progress: 100 }));
}

/** That `count` images were cut short when the page was left; undefined for none. */
function cutText(count = 0): string | undefined {
  if (count === 0) {
    return undefined;
  }
  return count === 1 ? m.intake_refs_cut_one() : m.intake_refs_cut_other({ count: String(count) });
}

/** The list with `patch` applied to the image `id`; the same list when it is no longer there. */
function withPatch(
  items: readonly ReferenceItem[],
  id: string,
  patch: Partial<ReferenceItem>,
): readonly ReferenceItem[] {
  const at = items.findIndex((item) => item.id === id);
  const item = items[at];
  return item === undefined ? items : items.with(at, { ...item, ...patch });
}

/** Why the images hold the submit back, while they do. */
function heldBackBy(items: readonly ReferenceItem[]): string | undefined {
  if (items.some(({ state }) => state === "uploading")) {
    return m.intake_refs_wait();
  }
  return items.some(({ state }) => state === "failed") ? m.intake_refs_failed() : undefined;
}

/** The media ids a lead can carry: only the images that are in. */
function sentIds(items: readonly ReferenceItem[]): readonly string[] {
  return items.flatMap(({ mediaId, state }) => (state === "sent" && mediaId !== undefined ? [mediaId] : []));
}

export type { ReferenceItem };
export { ACCEPTED_TYPES, cutText, heldBackBy, keptItems, MAX_REFERENCES, planAdd, sentIds, withPatch };
