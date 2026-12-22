import { useSearch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { GalleryColumns } from "./GalleryColumns.tsx";
import type { Tile } from "./GalleryColumns.tsx";
import { GalleryFilters } from "./GalleryFilters.tsx";
import type { PublicPost, PublicPostList } from "./loadStudio.ts";
import { useGalleryPages } from "./useGalleryPages.ts";
import { useGalleryUrl } from "./useGalleryUrl.ts";

/** Each post as its cover image. A post whose images are not ready yet has none and is left out. */
function tilesOf(posts: PublicPost[]): Tile[] {
  return posts.flatMap((post) => {
    const image = post.images[post.cover] ?? post.images[0];
    return image === undefined ? [] : [{ post, image }];
  });
}

/** Whether any of the posts carries a tag or a photo's Tipo: something to filter by. */
function anyTagged(posts: PublicPost[]): boolean {
  return posts.some((post) => post.styles.length > 0 || post.images.some((image) => image.tag !== undefined));
}

/** True from the first time `now` is: "Filtrar", once shown, stays, so focus is never lost with it. */
function useOnceTrue(now: boolean): boolean {
  const [was, setWas] = useState(now);
  if (now && !was) {
    setWas(true);
  }
  return was || now;
}

/**
 * The studio's work on `/{slug}`: each post's cover image, linking to its page. "Ver mais" adds the next
 * page in place and moves focus to its first tile. The URL holds the filter: "Filtrar", a chip and
 * "Limpar" navigate, and the loader brings the new first page (`initial`, absent when that failed, which
 * `failure` then numbers).
 * Loaded after the hero, in its own chunk.
 * The caller leaves it out when there is nothing published: an empty state is for the owner, not a visitor.
 */
function Gallery({
  slug,
  initial,
  failure,
}: {
  slug: string;
  initial: PublicPostList | undefined;
  failure?: number | undefined;
}): ReactElement {
  const sort = useSearch({ strict: false, select: (search) => search.sort });
  const { version, posts, cursor, applied, pending, moreFailed, focusId, filterFailed, focused, loadMore } =
    useGalleryPages(slug, initial, sort);
  const tiles = tilesOf(posts);
  const empty = !filterFailed && applied.length > 0 && tiles.length === 0;

  const url = useGalleryUrl(slug);
  const offered = useOnceTrue(url.tags.length > 0 || applied.length > 0 || anyTagged(posts));
  // What was pressed to clear goes away with the filters: focus moves to "Filtrar", which stays.
  const filterButton = useRef<HTMLButtonElement>(null);
  const clear = useCallback(() => {
    filterButton.current?.focus();
    url.clear();
  }, [url]);

  return (
    <section aria-labelledby="studio-gallery" className="flex flex-col gap-8">
      <h2 id="studio-gallery" className="sr-only">
        {m.studio_gallery_title()}
      </h2>
      <GalleryFilters
        slug={slug}
        url={url}
        applied={applied}
        offered={offered}
        failed={filterFailed}
        failure={failure}
        button={filterButton}
        onClear={clear}
      />
      {/* Always here, so that a change of the filter is announced: the count, or that nothing matches. */}
      <output className={empty ? "block text-base text-muted-foreground" : "sr-only"}>
        {!(filterFailed && tiles.length === 0) && (
          // A new node for each new page, so the same count is announced again.
          <span key={version}>
            {empty ? m.studio_gallery_empty() : m.studio_gallery_shown({ count: String(tiles.length) })}
          </span>
        )}
      </output>
      {tiles.length === 0 && url.tags.length > 0 && (empty || filterFailed) && (
        <Button className="self-start" onPress={clear}>
          {m.studio_gallery_clear_filters()}
        </Button>
      )}
      <GalleryColumns slug={slug} tiles={tiles} focusId={focusId} onFocused={focused} />
      {cursor !== undefined && (
        <div className="flex flex-col items-center gap-4">
          {moreFailed && <ErrorNote>{m.studio_gallery_more_failed()}</ErrorNote>}
          {/* Held while a filter loads: a tile added now would take focus and then be replaced. */}
          <Button isPending={pending || url.loading} onPress={loadMore}>
            {m.studio_gallery_more()}
          </Button>
        </div>
      )}
    </section>
  );
}

export { Gallery };
