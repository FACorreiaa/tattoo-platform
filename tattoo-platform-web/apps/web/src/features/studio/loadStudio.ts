import type { components } from "@tp/api-client";
import { preload } from "react-dom";

import { apiClient } from "@/lib/api.ts";

import type { GallerySearch } from "./gallerySearch.ts";
import { heroSizes, largestSource, srcSet } from "./publicImage.ts";

type PublicStudio = components["schemas"]["PublicStudio"];
type PublicImage = components["schemas"]["PublicImage"];
type PublicStyle = components["schemas"]["PublicStyle"];
type PublicPost = components["schemas"]["PublicPost"];
type PublicPostList = components["schemas"]["PublicPostList"];
type PublicTagGroup = components["schemas"]["PublicTagGroup"];
type StudioLookup = { found: true; studio: PublicStudio } | { found: false };
/** `posts` is absent when a filtered page could not be loaded: the studio still shows. */
type StudioPageLookup = { found: true; studio: PublicStudio; posts: PublicPostList | undefined } | { found: false };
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

/** Which page of posts: after `cursor`, carrying the tags `tag`, in the order `sort`. */
interface PostQuery extends GallerySearch {
  cursor?: string | undefined;
}

/**
 * A page of the studio's published posts. `undefined` for an unknown slug (the studio lookup says so);
 * anything else unexpected throws.
 */
async function loadPosts(slug: string, { cursor, tag, sort }: PostQuery = {}): Promise<PublicPostList | undefined> {
  const query = {
    ...(cursor === undefined ? {} : { cursor }),
    ...(tag === undefined ? {} : { tag }),
    ...(sort === undefined ? {} : { sort }),
  };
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

/** The filter's choices: the values the studio's visible posts carry, by group. */
async function loadTags(slug: string): Promise<PublicTagGroup[]> {
  const { data, response } = await apiClient.GET("/public/studios/{slug}/tags", { params: { path: { slug } } });
  if (data === undefined) {
    throw new Error(`GET /public/studios/${slug}/tags answered ${response.status}`);
  }
  return data.groups;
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

/**
 * `/{slug}`: the studio and its first page of posts, asked for at the same time. A filtered page that
 * fails leaves the studio on screen, where the gallery says so; the unfiltered one fails the page.
 */
async function loadStudioPage(slug: string, search: GallerySearch = {}): Promise<StudioPageLookup> {
  let failed = false;
  const [lookup, posts] = await Promise.all([
    loadStudio(slug).then(preloadCover),
    // Only the filter and the order: a link can carry anything else, a stale cursor included.
    loadPosts(slug, { tag: search.tag, sort: search.sort }).catch((error: unknown) => {
      if (search.tag === undefined) {
        throw error;
      }
      failed = true;
      return undefined;
    }),
  ]);
  if (!lookup.found) {
    return { found: false };
  }
  if (posts === undefined && !failed) {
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
  PublicTagGroup,
  StudioLookup,
  StudioPageLookup,
};
export { loadPostPage, loadPosts, loadStudio, loadStudioPage, loadTags };
