import type { StyleGroupList } from "@/features/styles/groupsQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { Post, PostFields } from "./portfolioQueries.ts";
import { characterCount, MAX_ALT, MAX_CAPTION, MAX_CREDIT, MAX_TITLE } from "./portfolioQueries.ts";
import type { UploadItem } from "./uploadSteps.ts";

type PostField = "title" | "caption" | "credit" | "images" | "styles";
type PostErrors = Partial<Record<PostField, string>>;
/** What the artist asked for: keep it as a draft, put it on the page, save a published post, or take it off. */
type PostAction = "draft" | "publish" | "save" | "unpublish";
/** What was done, said under the buttons once it is. */
type PostNote = "saved" | "changes" | "published" | "unpublished";

/** The text the artist is writing, as typed. */
interface PostText {
  title: string;
  caption: string;
  credit: string;
}

/** The 422s that belong to one field; any other is said below the buttons. */
const FIELD_OF_CODE: Readonly<Record<string, PostField>> = {
  invalid_title: "title",
  invalid_caption: "caption",
  invalid_credit: "credit",
  invalid_alt: "images",
  invalid_style: "styles",
  too_many_tags: "styles",
  invalid_photo_style: "images",
  invalid_media: "images",
  invalid_media_count: "images",
  media_not_found: "images",
  media_not_ready: "images",
};

const NOTE_TEXTS: Readonly<Record<PostNote, () => string>> = {
  saved: () => m.post_saved(),
  changes: () => m.post_changes_saved(),
  published: () => m.post_published_note(),
  unpublished: () => m.post_unpublished_note(),
};

const FULL = 100;

/** A saved post's images as the uploader holds them: keyed by media id, polled if still processing. */
function itemsOf(post: Post | undefined): UploadItem[] {
  return (post?.media ?? []).map((media) => ({
    id: media.mediaId,
    mediaId: media.mediaId,
    state: media.state === "ready" || media.state === "failed" ? media.state : "processing",
    error: media.state === "failed" ? m.media_failed_processing() : undefined,
    progress: FULL,
    sources: media.sources,
    width: media.width,
    height: media.height,
  }));
}

/** A saved post's alt texts, by the image's id in the uploader. */
function altsOf(post: Post | undefined): Record<string, string> {
  return Object.fromEntries((post?.media ?? []).map((media) => [media.mediaId, media.alt ?? ""]));
}

/** A saved post's Tipos, by the image's id in the uploader. */
function tiposOf(post: Post | undefined): Record<string, string> {
  return Object.fromEntries((post?.media ?? []).map((media) => [media.mediaId, media.photoStyleId ?? ""]));
}

/**
 * The saved post has a tag or a Tipo the groups do not. Values are only ever archived, never deleted, so
 * the groups are then out of date.
 */
function lacksSavedValues(catalogue: StyleGroupList, post: Post): boolean {
  const all = [...catalogue.items.flatMap((group) => group.values), ...catalogue.ungrouped];
  const known = new Set(all.map(({ id }) => id));
  const saved = [...post.styleIds, ...post.media.flatMap((media) => media.photoStyleId ?? [])];
  return saved.some((id) => !known.has(id));
}

/**
 * The tags to send: the chosen ones the studio's groups know as a post's, archived ones included, since
 * the API keeps an archived tag the post already has. Until the groups are known nothing is said, and the
 * API leaves the tags as they are.
 */
function tagIdsToSend(chosen: readonly string[], catalogue: StyleGroupList | undefined): string[] | undefined {
  if (catalogue === undefined) {
    return undefined;
  }
  const postValues = catalogue.items.flatMap((group) => (group.target === "post" ? group.values : []));
  const known = new Set([...postValues, ...catalogue.ungrouped].map(({ id }) => id));
  return chosen.filter((id) => known.has(id));
}

/** `fields` with the style tags when they are known to send; without them the API leaves the tags alone. */
function withStyles(fields: PostFields, styleIds: string[] | undefined): PostFields {
  return styleIds === undefined ? fields : { ...fields, styleIds };
}

/** What the artist wrote about each image, by the image's id in the uploader. */
interface ImageNotes {
  alts: Readonly<Record<string, string>>;
  tipos: Readonly<Record<string, string>>;
}

/**
 * The body for the API: the text, and every image that has a media, in order, with its alt text and its
 * Tipo. The API takes a Tipo left out as none, so every image that has one sends it.
 */
function fieldsOf(text: PostText, items: readonly UploadItem[], { alts, tipos }: ImageNotes): PostFields {
  return {
    title: text.title.trim(),
    caption: text.caption,
    credit: text.credit.trim(),
    media: items.flatMap((item) => {
      if (item.mediaId === undefined) {
        return [];
      }
      const image = { mediaId: item.mediaId, alt: (alts[item.id] ?? "").trim() };
      const tipo = tipos[item.id] ?? "";
      return [tipo === "" ? image : { ...image, photoStyleId: tipo }];
    }),
  };
}

interface ProblemOptions {
  /** The caller is a guest, whose public post shows their credit (ruling 9 with P1). */
  creditRequired?: boolean | undefined;
  /** The action makes the post public, or keeps it public: publishing, or saving a published post. */
  publishing?: boolean | undefined;
}

/** What is plainly wrong, said as the API would refuse it; the API checks the rest. */
function problems(fields: PostFields, { creditRequired = false, publishing = false }: ProblemOptions = {}): PostErrors {
  const found: PostErrors = {};
  if (characterCount(fields.title) > MAX_TITLE) {
    found.title = m.post_error_title();
  }
  if (characterCount(fields.caption) > MAX_CAPTION) {
    found.caption = m.post_error_caption();
  }
  if (characterCount(fields.credit) > MAX_CREDIT) {
    found.credit = m.post_error_credit();
  } else if (creditRequired && publishing && fields.credit.trim() === "") {
    found.credit = m.post_credit_required();
  }
  if (fields.media.length === 0) {
    found.images = m.post_error_no_images();
  } else if (fields.media.some((media) => characterCount(media.alt ?? "") > MAX_ALT)) {
    found.images = m.post_error_alt();
  }
  return found;
}

/** Where the images stand, for the actions: saving waits for uploads, publishing for every image. */
interface Readiness {
  /** A draft can be saved: every image has reached the server and none failed. */
  canSave: boolean;
  /** Every image is ready: the post can be published, or a published one saved. */
  allReady: boolean;
}

function readinessOf(items: readonly UploadItem[]): Readiness {
  const settledOrProcessing = items.every((item) => item.state !== "uploading" && item.state !== "failed");
  return {
    canSave: items.length > 0 && settledOrProcessing,
    allReady: items.length > 0 && items.every((item) => item.state === "ready"),
  };
}

export type { PostAction, PostErrors, PostField, PostNote, PostText, ProblemOptions, Readiness };
export {
  altsOf,
  FIELD_OF_CODE,
  fieldsOf,
  itemsOf,
  lacksSavedValues,
  NOTE_TEXTS,
  problems,
  readinessOf,
  tagIdsToSend,
  tiposOf,
  withStyles,
};
