// No imports: the route validates its search in the first load of every public page.

/** The gallery's filter and order, as the URL of `/{slug}` carries them. */
interface GallerySearch {
  tag?: string[] | undefined;
  sort?: "recent" | undefined;
}

/** The API applies no more than this many. */
const MAX_TAGS = 20;
const UUID = /^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/iu;

/**
 * What the gallery can use of a link's search: anything may arrive, and none of it is an error. Both keys
 * are always answered, because the router keeps the raw value of a key left out.
 */
function validateGallerySearch(raw: Record<string, unknown>): GallerySearch {
  const sent: unknown[] = Array.isArray(raw["tag"]) ? raw["tag"] : [raw["tag"]];
  // In lower case, as the API writes them: the gallery compares the two.
  const ids = sent.filter((id): id is string => typeof id === "string" && UUID.test(id)).map((id) => id.toLowerCase());
  const tag = [...new Set(ids)].slice(0, MAX_TAGS);
  return { tag: tag.length > 0 ? tag : undefined, sort: raw["sort"] === "recent" ? "recent" : undefined };
}

export type { GallerySearch };
export { validateGallerySearch };
