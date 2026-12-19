import type { components } from "@tp/api-client";
import { preload } from "react-dom";

import { apiClient } from "@/lib/api.ts";

import { heroSizes, largestSource, srcSet } from "./publicImage.ts";

type PublicStudio = components["schemas"]["PublicStudio"];
type PublicImage = components["schemas"]["PublicImage"];
type PublicStyle = components["schemas"]["PublicStyle"];
type PublicPost = components["schemas"]["PublicPost"];
type PublicPostList = components["schemas"]["PublicPostList"];
type StudioLookup = { found: true; studio: PublicStudio } | { found: false };
type StudioPageLookup = { found: true; studio: PublicStudio; posts: PublicPostList } | { found: false };
/** A post page's answer: the post, or not found with the studio when only the post is missing. */
type PostPageLookup =
  | { found: true; studio: PublicStudio; post: PublicPost }
  | { found: false; studio?: PublicStudio | undefined };

const NOT_FOUND = 404;

/** `GET /public/studios/{slug}`. An unknown slug is an answer; anything else unexpected throws. */
async function loadStudio(slug: string): Promise<StudioLookup> {
  const { data, response } = await apiClient.GET("/public/studios/{slug}", { params: { path: { slug } } });
  if (response.status === NOT_FOUND) {
    return { found: false };
  }
  if (data === undefined) {
    throw new Error(`GET /public/studios/${slug} answered ${response.status}`);
  }
  return { found: true, studio: data };
}

/**
 * A page of the studio's published posts, newest first, after `cursor`. `undefined` for an unknown
 * slug (the studio lookup says so); anything else unexpected throws. With `style`, only the posts tagged with it.
 */
async function loadPosts(slug: string, cursor?: string, style?: string): Promise<PublicPostList | undefined> {
  const query = { ...(cursor === undefined ? {} : { cursor }), ...(style === undefined ? {} : { style }) };
  const { data, response } = await apiClient.GET("/public/studios/{slug}/posts", {
    params: { path: { slug }, query },
  });
  if (response.status === NOT_FOUND) {
    return undefined;
  }
  if (data === undefined) {
    throw new Error(`GET /public/studios/${slug}/posts answered ${response.status}`);
  }
  return data;
}

/**
 * The cover is the page's largest paint (DESIGN.md section 9). Asking for it as soon as the studio
 * arrives, while the first posts are still loading, starts it before the page renders. It is the only
 * image preloaded.
 */
function preloadCover(lookup: StudioLookup): StudioLookup {
  const cover = lookup.found ? lookup.studio.profile.cover : undefined;
  const fallback = cover === undefined ? undefined : largestSource(cover);
  if (cover !== undefined && fallback !== undefined) {
    preload(fallback.url, {
      as: "image",
      imageSrcSet: srcSet(cover),
      imageSizes: heroSizes(cover),
      fetchPriority: "high",
    });
  }
  return lookup;
}

/** `/{slug}`: the studio and its first page of posts, asked for at the same time. */
async function loadStudioPage(slug: string): Promise<StudioPageLookup> {
  const [lookup, posts] = await Promise.all([loadStudio(slug).then(preloadCover), loadPosts(slug)]);
  if (!lookup.found) {
    return { found: false };
  }
  if (posts === undefined) {
    throw new Error(`GET /public/studios/${slug}/posts answered 404 for a studio that exists`);
  }
  return { found: true, studio: lookup.studio, posts };
}

/** `/{slug}/p/{postId}`: the studio, for its name and the way back, and the post, at the same time. */
async function loadPostPage(slug: string, postId: string): Promise<PostPageLookup> {
  const [lookup, { data, response }] = await Promise.all([
    loadStudio(slug),
    apiClient.GET("/public/studios/{slug}/posts/{postId}", { params: { path: { slug, postId } } }),
  ]);
  if (!lookup.found) {
    return { found: false };
  }
  if (response.status === NOT_FOUND) {
    return { found: false, studio: lookup.studio };
  }
  if (data === undefined) {
    throw new Error(`GET /public/studios/${slug}/posts/${postId} answered ${response.status}`);
  }
  return { found: true, studio: lookup.studio, post: data };
}

export type {
  PostPageLookup,
  PublicImage,
  PublicPost,
  PublicPostList,
  PublicStudio,
  PublicStyle,
  StudioLookup,
  StudioPageLookup,
};
export { loadPostPage, loadPosts, loadStudio, loadStudioPage };
