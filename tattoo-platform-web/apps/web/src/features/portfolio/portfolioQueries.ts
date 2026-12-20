import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { failureMessage } from "@/features/clients/clientQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type Media = components["schemas"]["Media"];
type MediaKind = components["schemas"]["CreateMediaUploadRequest"]["kind"];
type MediaSource = components["schemas"]["MediaSource"];
type MediaUpload = components["schemas"]["MediaUpload"];
type Post = components["schemas"]["Post"];
type PostMediaInput = components["schemas"]["PostMediaInput"];
type PublicStyle = components["schemas"]["PublicStyle"];
type PostState = Post["state"];
type FailureReason = NonNullable<Media["failureReason"]>;

/** The API's own limits (`platform/media` and the post validators), checked here before any request. */
const ACCEPTED_TYPES: readonly string[] = ["image/jpeg", "image/png", "image/webp"];
/** 20 MiB. */
const MAX_BYTES = 20_971_520;
const MAX_POST_IMAGES = 20;
const MAX_TITLE = 120;
const MAX_CAPTION = 2200;
const MAX_CREDIT = 80;
const MAX_ALT = 300;
/** The API takes at most three style tags on a post. */
const MAX_POST_STYLES = 3;
const ASTRAL = /[\u{10000}-\u{10FFFF}]/gu;

/** Each refusal a media, post or profile operation can get, in words. The API's own message is never shown. */
const PORTFOLIO_REFUSALS: Readonly<Record<string, () => string>> = {
  invalid_media_type: () => m.media_error_type(),
  invalid_media_size: () => m.media_error_size(),
  invalid_media_count: () => m.post_error_media_count(),
  invalid_media: () => m.post_error_media(),
  media_not_found: () => m.media_error_not_found(),
  media_not_ready: () => m.post_error_media_not_ready(),
  upload_incomplete: () => m.media_error_upload(),
  uploads_unavailable: () => m.media_unavailable(),
  invalid_title: () => m.post_error_title(),
  invalid_caption: () => m.post_error_caption(),
  invalid_credit: () => m.post_error_credit(),
  invalid_alt: () => m.post_error_alt(),
  invalid_style: () => m.post_error_style(),
  invalid_bio: () => m.profile_error_bio(),
  invalid_links: () => m.profile_error_links(),
  post_not_found: () => m.post_not_found_console(),
  not_post_artist: () => m.post_error_not_artist(),
  owner_only: () => m.owner_only(),
};

/** Why the variants could not be made, in words (`Media.failureReason`). */
const FAILURE_REASONS: Readonly<Record<FailureReason, () => string>> = {
  upload_mismatch: () => m.media_failed_mismatch(),
  unsupported: () => m.media_failed_unsupported(),
  too_large: () => m.media_failed_too_large(),
  processing_failed: () => m.media_failed_processing(),
};

/** What to say for a refused portfolio or profile operation; the client refusals (a guest's 403) next, then `fallback`. */
function portfolioFailureMessage(error: unknown, fallback: () => string): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : PORTFOLIO_REFUSALS[code];
  return say === undefined ? failureMessage(error, fallback) : say();
}

/** How many characters the API counts: code points, as Go's `utf8.RuneCountInString` does, never UTF-16 units. */
function characterCount(text: string): number {
  // Each code point past U+FFFF is two UTF-16 units in `length`, and one rune to Go.
  return text.length - (text.match(ASTRAL)?.length ?? 0);
}

/** The widest variant first is never right for a thumbnail: the API lists them smallest first. */
function smallestSource(sources: readonly MediaSource[]): MediaSource | undefined {
  return sources[0];
}

/** The variants as a `srcset`, each URL with its real pixel width, never its box (ruling T2). */
function srcSetOf(sources: readonly MediaSource[]): string {
  return sources.map((source) => `${source.url} ${source.width}w`).join(", ");
}

async function createUpload(kind: MediaKind, file: File): Promise<MediaUpload> {
  const { data, error, response } = await apiClient.POST("/media/uploads", {
    body: { kind, contentType: file.type, bytes: file.size },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /media/uploads", response, error);
  }
  return data;
}

async function completeUpload(mediaId: string): Promise<Media> {
  const { data, error, response } = await apiClient.POST("/media/{mediaId}/complete", {
    params: { path: { mediaId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /media/{mediaId}/complete", response, error);
  }
  return data;
}

async function fetchMedia(mediaId: string): Promise<Media> {
  const { data, error, response } = await apiClient.GET("/media/{mediaId}", { params: { path: { mediaId } } });
  if (data === undefined) {
    throw new ApiFailureError("GET /media/{mediaId}", response, error);
  }
  return data;
}

async function fetchPosts(): Promise<Post[]> {
  const { data, error, response } = await apiClient.GET("/posts");
  if (data === undefined) {
    throw new ApiFailureError("GET /posts", response, error);
  }
  return data.items;
}

async function fetchPost(postId: string): Promise<Post> {
  const { data, error, response } = await apiClient.GET("/posts/{postId}", { params: { path: { postId } } });
  if (data === undefined) {
    throw new ApiFailureError("GET /posts/{postId}", response, error);
  }
  return data;
}

/** Every key below starts with these two, so a write invalidates one studio's posts at once. */
function postsKey(studioSlug: string): readonly ["posts", string] {
  return ["posts", studioSlug];
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function postsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...postsKey(studioSlug), "list"],
    queryFn: fetchPosts,
    retry: retryOnlyFailures,
  });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function postQuery(studioSlug: string, postId: string) {
  return queryOptions({
    queryKey: [...postsKey(studioSlug), "detail", postId],
    queryFn: () => fetchPost(postId),
    retry: retryOnlyFailures,
  });
}

/** `GET /public/studios/{slug}/styles`: the active styles, open to anyone, so guest artists can use it too. */
async function fetchPublicStyles(studioSlug: string): Promise<PublicStyle[]> {
  const { data, error, response } = await apiClient.GET("/public/studios/{slug}/styles", {
    params: { path: { slug: studioSlug } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /public/studios/{slug}/styles", response, error);
  }
  return data.items;
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function publicStylesQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...postsKey(studioSlug), "styles"],
    queryFn: () => fetchPublicStyles(studioSlug),
    retry: retryOnlyFailures,
  });
}

interface PostFields {
  title: string;
  caption: string;
  credit: string;
  /** Every image, in order: the server applies the difference (ruling T10). */
  media: PostMediaInput[];
  /** The style tags, active ones only. Left out, the API keeps a post's tags as they are (and a new post has none). */
  styleIds?: string[];
}

/** Creates the post, as a draft or published at once. */
async function createPost(fields: PostFields, publish: boolean): Promise<Post> {
  const { data, error, response } = await apiClient.POST("/posts", { body: { ...fields, publish } });
  if (data === undefined) {
    throw new ApiFailureError("POST /posts", response, error);
  }
  return data;
}

/** Replaces the post's text and its whole ordered list of images. */
async function updatePost(postId: string, fields: PostFields): Promise<Post> {
  const { data, error, response } = await apiClient.PATCH("/posts/{postId}", {
    params: { path: { postId } },
    body: fields,
  });
  if (data === undefined) {
    throw new ApiFailureError("PATCH /posts/{postId}", response, error);
  }
  return data;
}

/** Puts the post on the studio's page, or takes it off. */
async function setPublished(postId: string, published: boolean): Promise<Post> {
  const params = { params: { path: { postId } } };
  const answer = published
    ? await apiClient.POST("/posts/{postId}/publish", params)
    : await apiClient.POST("/posts/{postId}/unpublish", params);
  if (answer.data === undefined) {
    throw new ApiFailureError(published ? "publishing a post" : "unpublishing a post", answer.response, answer.error);
  }
  return answer.data;
}

/** Deletes the post, its images and their files. */
async function deletePost(postId: string): Promise<void> {
  const { error, response } = await apiClient.DELETE("/posts/{postId}", { params: { path: { postId } } });
  if (!response.ok) {
    throw new ApiFailureError("DELETE /posts/{postId}", response, error);
  }
}

/** A post's state, in words. */
const STATE_LABELS: Readonly<Record<PostState, () => string>> = {
  draft: () => m.post_state_draft(),
  published: () => m.post_state_published(),
  unpublished: () => m.post_state_unpublished(),
};

export type { FailureReason, Media, MediaKind, MediaSource, MediaUpload, Post, PostFields, PostState, PublicStyle };
export {
  ACCEPTED_TYPES,
  characterCount,
  completeUpload,
  createPost,
  createUpload,
  deletePost,
  FAILURE_REASONS,
  fetchMedia,
  MAX_ALT,
  MAX_BYTES,
  MAX_CAPTION,
  MAX_CREDIT,
  MAX_POST_IMAGES,
  MAX_POST_STYLES,
  MAX_TITLE,
  portfolioFailureMessage,
  postQuery,
  postsKey,
  postsQuery,
  publicStylesQuery,
  setPublished,
  smallestSource,
  srcSetOf,
  STATE_LABELS,
  updatePost,
};
