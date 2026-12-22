import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useRef } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { useMediaQuery } from "@/ui/useMediaQuery.ts";

import { GalleryFilters } from "./GalleryFilters.tsx";
import type { PublicImage, PublicPost, PublicPostList } from "./loadStudio.ts";
import { StudioImage } from "./StudioImage.tsx";
import { useGalleryPages } from "./useGalleryPages.ts";

/** Three columns from `md` up, two on a phone (DESIGN.md section 5). */
const WIDE = "(min-width: 48rem)";
const PHONE_COLUMNS = 2;
const WIDE_COLUMNS = 3;
/** A tile's slot: a third of the page column from `md` (72rem at most), half the phone's width below. */
const TILE_SIZES = "(min-width: 72rem) 23rem, (min-width: 48rem) 31vw, 46vw";

interface Tile {
  post: PublicPost;
  image: PublicImage;
}

/**
 * Deals the tiles into `count` columns, each to the shortest column so far, measured in heights at a
 * column's width. Each image keeps its own shape, uncropped (DESIGN.md section 9), and a later page only
 * adds to the columns' feet: nothing already shown moves.
 */
function columnsOf(tiles: Tile[], count: number): Tile[][] {
  const columns: Tile[][] = Array.from({ length: count }, () => []);
  const heights: number[] = Array.from({ length: count }, () => 0);
  for (const tile of tiles) {
    const shortest = heights.indexOf(Math.min(...heights));
    columns[shortest]?.push(tile);
    heights[shortest] = (heights[shortest] ?? 0) + tile.image.height / tile.image.width;
  }
  return columns;
}

/** Each post as its cover image. A post whose images are not ready yet has none and is left out. */
function tilesOf(posts: PublicPost[]): Tile[] {
  return posts.flatMap((post) => {
    const image = post.images[post.cover] ?? post.images[0];
    return image === undefined ? [] : [{ post, image }];
  });
}

/** One post: its cover image, linking to its page. Takes focus when it is the first of a page just added. */
function GalleryTile({
  slug,
  tile,
  focus,
  onFocused,
}: {
  slug: string;
  tile: Tile;
  focus: boolean;
  onFocused: () => void;
}): ReactElement {
  const params = useMemo(() => ({ slug, postId: tile.post.id }), [slug, tile.post.id]);
  const link = useRef<HTMLAnchorElement>(null);
  useEffect(() => {
    if (focus) {
      link.current?.focus();
      // Once: a tile remounted later (the columns change when a phone turns) must not take focus again.
      onFocused();
    }
  }, [focus, onFocused]);
  return (
    <li>
      <Link ref={link} to="/$slug/p/$postId" params={params} className="block rounded-sm">
        <StudioImage image={tile.image} sizes={TILE_SIZES} load="lazy" className="h-auto w-full rounded-sm bg-card" />
      </Link>
    </li>
  );
}

/**
 * The studio's work on `/{slug}`: each post's cover image, linking to its page. "Ver mais" adds the next
 * page in place and moves focus to its first tile. The URL holds the filter: "Filtrar", a chip and
 * "Limpar" navigate, and the loader brings the new first page (`initial`, absent when that failed).
 * Loaded after the hero, in its own chunk.
 * The caller leaves it out when there is nothing published: an empty state is for the owner, not a visitor.
 */
function Gallery({ slug, initial }: { slug: string; initial: PublicPostList | undefined }): ReactElement {
  const sort = useSearch({ strict: false, select: (search) => search.sort });
  const { version, posts, cursor, applied, pending, moreFailed, focusId, filterFailed, focused, loadMore } =
    useGalleryPages(slug, initial, sort);
  const tiles = tilesOf(posts);
  const columns = columnsOf(tiles, useMediaQuery(WIDE) ? WIDE_COLUMNS : PHONE_COLUMNS);
  const empty = !filterFailed && applied.length > 0 && tiles.length === 0;

  const navigate = useNavigate();
  // What was pressed to clear goes away with the filters: focus moves to "Filtrar", which stays.
  const filterButton = useRef<HTMLButtonElement>(null);
  const clear = useCallback(() => {
    filterButton.current?.focus();
    void navigate({ to: "/$slug", params: { slug }, search: {}, resetScroll: false });
  }, [navigate, slug]);

  return (
    <section aria-labelledby="studio-gallery" className="flex flex-col gap-8">
      <h2 id="studio-gallery" className="sr-only">
        {m.studio_gallery_title()}
      </h2>
      <GalleryFilters
        slug={slug}
        sort={sort}
        applied={applied}
        failed={filterFailed}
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
      {tiles.length === 0 && (empty || filterFailed) && (
        <Button className="self-start" onPress={clear}>
          {m.studio_gallery_clear_filters()}
        </Button>
      )}
      <div className="grid grid-cols-2 items-start gap-2 md:grid-cols-3 md:gap-4">
        {columns.map((column, index) => (
          // oxlint-disable-next-line react/no-array-index-key -- a column is its position
          <ul key={index} className="flex flex-col gap-2 md:gap-4">
            {column.map((tile) => (
              <GalleryTile
                key={tile.post.id}
                slug={slug}
                tile={tile}
                focus={tile.post.id === focusId}
                onFocused={focused}
              />
            ))}
          </ul>
        ))}
      </div>
      {cursor !== undefined && (
        <div className="flex flex-col items-center gap-4">
          {moreFailed && <ErrorNote>{m.studio_gallery_more_failed()}</ErrorNote>}
          <Button isPending={pending} onPress={loadMore}>
            {m.studio_gallery_more()}
          </Button>
        </div>
      )}
    </section>
  );
}

export { Gallery };
