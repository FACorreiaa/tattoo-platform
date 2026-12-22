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
/**
 * `posts` is absent when their page could not be loaded and the studio still shows; `failure` then
 * numbers the failure, so that one after another is told apart.
 */
type StudioPageLookup =
  | { found: true; studio: PublicStudio; posts: PublicPostList | undefined; failure?: number }
  | { found: false };
/** A post page's answer: the post, or not found with the studio when only the post is missing. */
type PostPageLookup =
  | { found: true; studio: PublicStudio; post: PublicPost }
  | { found: false; studio?: PublicStudio | undefined };

const NOT_FOUND = 404;

/** The studios loaded in this visit, for a later load that cannot reach the API. */
const seen = new Map<string, PublicStudio>();
let failures = 0;

/** Drops what was kept from earlier loads. For tests: the app keeps it as long as the tab lives. */
function forgetVisit(): void {
  seen.clear();
  failures = 0;
}

/** `GET /public/studios/{slug}`. An unknown slug is an answer; anything else unexpected throws. */
async function loadStudio(slug: string): Promise<StudioLookup> {
  const { data, response } = await apiClient.GET("/public/studios/{slug}", { params: { path: { slug } } });
  if (response.status === NOT_FOUND) {
    seen.delete(slug);
    return { found: false };
  }
  if (data === undefined) {
    throw new Error(`GET /public/studios/${slug} answered ${response.status}`);
  }
  seen.set(slug, data);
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

/** The studio's page when its posts could not be loaded, numbered. */
function withoutPosts(studio: PublicStudio): StudioPageLookup {
  failures += 1;
  return { found: true, studio, posts: undefined, failure: failures };
}

/**
 * `/{slug}`: the studio and its first page of posts, asked for at the same time. Once the studio has
 * loaded in this visit, a request that fails leaves the page on screen: the studio as last seen, and no
 * posts, which the gallery says. A first visit fails the page, unless only a filtered list did.
 */
async function loadStudioPage(slug: string, search: GallerySearch = {}): Promise<StudioPageLookup> {
  const known = seen.get(slug);
  let studioFailed = false;
  let postsFailed = false;
  const studio = async (): Promise<StudioLookup> => {
    try {
      return await loadStudio(slug);
    } catch (error) {
      if (known === undefined) {
        throw error;
      }
      studioFailed = true;
      return { found: true, studio: known };
    }
  };
  const firstPage = async (): Promise<PublicPostList | undefined> => {
    try {
      // Only the filter and the order: a link can carry anything else, a stale cursor included.
      return await loadPosts(slug, { tag: search.tag, sort: search.sort });
    } catch (error) {
      if (known === undefined && search.tag === undefined) {
        throw error;
      }
      postsFailed = true;
      return undefined;
    }
  };
  const [lookup, posts] = await Promise.all([studio().then(preloadCover), firstPage()]);
  if (!lookup.found) {
    return { found: false };
  }
  if (posts !== undefined) {
    return { found: true, studio: lookup.studio, posts };
  }
  if (postsFailed) {
    return withoutPosts(lookup.studio);
  }
  // The posts answered 404. With a studio only remembered, that is the studio gone.
  if (studioFailed) {
    return { found: false };
  }
  throw new Error(`GET /public/studios/${slug}/posts answered 404 for a studio that exists`);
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
export { forgetVisit, loadPostPage, loadPosts, loadStudio, loadStudioPage, loadTags };
