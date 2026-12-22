import { codeOf } from "@/lib/apiFailure.ts";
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

const UPLOAD_REFUSALS: Readonly<Record<string, () => string>> = {
  invalid_media_type: () => m.media_error_type(),
  invalid_media_size: () => m.intake_refs_error_size(),
  upload_incomplete: () => m.media_error_upload(),
  too_many_sessions: () => m.intake_error_too_many(),
};

/** Why one image was not sent, in words. The API's own message is never shown. */
function uploadFailure(error: unknown): string {
  const say = UPLOAD_REFUSALS[codeOf(error) ?? ""];
  return say === undefined ? m.intake_refs_error_send() : say();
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

/** The media ids a lead can carry: only the images that are in. */
function sentIds(items: readonly ReferenceItem[]): readonly string[] {
  return items.flatMap(({ mediaId, state }) => (state === "sent" && mediaId !== undefined ? [mediaId] : []));
}

export type { ReferenceItem };
export { ACCEPTED_TYPES, cutText, keptItems, MAX_REFERENCES, planAdd, sentIds, uploadFailure, withPatch };
