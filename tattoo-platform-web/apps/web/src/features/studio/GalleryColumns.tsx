import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useEffect, useMemo, useRef } from "react";

import { useMediaQuery } from "@/ui/useMediaQuery.ts";

import type { PublicImage, PublicPost } from "./loadStudio.ts";
import { StudioImage } from "./StudioImage.tsx";

/** Four columns from `xl`, three from `md`, two on a phone (DESIGN.md section 8). */
const WIDEST = "(min-width: 80rem)";
const WIDE = "(min-width: 48rem)";
const PHONE_COLUMNS = 2;
const WIDE_COLUMNS = 3;
const WIDEST_COLUMNS = 4;
/** A tile's slot: a quarter of the page column from `xl` (72rem at most), a third from `md`, half the phone's width below. */
const TILE_SIZES = "(min-width: 80rem) 17rem, (min-width: 72rem) 23rem, (min-width: 48rem) 31vw, 46vw";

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

/** What the artist wrote and the post's styles, under the photo and never over it (DESIGN.md section 9). */
function Caption({ post, alt }: { post: PublicPost; alt: string }): ReactElement | undefined {
  const styles = post.styles.map(({ name }) => name).join(", ");
  if (post.title === undefined && styles === "") {
    return undefined;
  }
  return (
    <div className="flex flex-col pt-2 pb-4">
      {post.title !== undefined && (
        // The photo's description falls back to the title: the link has already said it.
        <span aria-hidden={post.title === alt || undefined} className="text-base font-medium break-words">
          {post.title}
        </span>
      )}
      {styles !== "" && <span className="text-sm break-words text-muted-foreground">{styles}</span>}
    </div>
  );
}

/**
 * One post: its cover image, linking to its page, and its caption, which a press follows too. Takes focus when
 * it is the first of a page just added.
 */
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
    <li className="group relative">
      <Link
        ref={link}
        to="/$slug/p/$postId"
        params={params}
        className="block rounded-sm after:absolute after:inset-0 after:content-['']"
      >
        <span className="block overflow-hidden rounded-sm bg-card">
          <StudioImage
            image={tile.image}
            sizes={TILE_SIZES}
            load="lazy"
            className="h-auto w-full transition-transform duration-base ease-out motion-safe:group-hover:scale-102"
          />
        </span>
      </Link>
      <Caption post={tile.post} alt={tile.image.alt} />
    </li>
  );
}

/** The tiles in two columns on a phone, three from `md`, four from `xl`. */
function GalleryColumns({
  slug,
  tiles,
  focusId,
  onFocused,
}: {
  slug: string;
  tiles: Tile[];
  focusId: string | undefined;
  onFocused: () => void;
}): ReactElement {
  const wide = useMediaQuery(WIDE) ? WIDE_COLUMNS : PHONE_COLUMNS;
  const columns = columnsOf(tiles, useMediaQuery(WIDEST) ? WIDEST_COLUMNS : wide);
  return (
    <div className="grid grid-cols-2 items-start gap-2 md:grid-cols-3 md:gap-4 xl:grid-cols-4">
      {columns.map((column, index) => (
        // oxlint-disable-next-line react/no-array-index-key -- a column is its position
        <ul key={index} className="flex flex-col gap-2 md:gap-4">
          {column.map((tile) => (
            <GalleryTile
              key={tile.post.id}
              slug={slug}
              tile={tile}
              focus={tile.post.id === focusId}
              onFocused={onFocused}
            />
          ))}
        </ul>
      ))}
    </div>
  );
}

export type { Tile };
export { GalleryColumns };
