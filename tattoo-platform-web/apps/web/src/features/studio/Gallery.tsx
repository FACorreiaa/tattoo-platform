import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { beacon } from "@/features/visitor/beacon.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { useMediaQuery } from "@/ui/useMediaQuery.ts";

import type { PublicImage, PublicPost, PublicPostList, PublicStyle } from "./loadStudio.ts";
import { loadPosts } from "./loadStudio.ts";
import { StudioImage } from "./StudioImage.tsx";
import { StyleChips } from "./StyleChips.tsx";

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

/** Each post as its first image. A post whose images are not ready yet has none and is left out. */
function tilesOf(posts: PublicPost[]): Tile[] {
  return posts.flatMap((post) => {
    const [image] = post.images;
    return image === undefined ? [] : [{ post, image }];
  });
}

/** One post: its first image, linking to its page. Takes focus when it is the first of a page just added. */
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

interface NextPage {
  posts: PublicPost[];
  /** Absent once the last page is shown. */
  cursor: string | undefined;
  pending: boolean;
  failed: boolean;
  /** The first post of the page just added, until it has taken focus. */
  focusId: string | undefined;
  /** The chosen style's id; all the work when absent. */
  style: string | undefined;
  /** Every style seen on an unfiltered page, in the order met: the chips stay when one is chosen. */
  styles: PublicStyle[];
  /** Asking for the chosen style's first page failed; what was shown is still shown. */
  filterFailed: boolean;
  focused: () => void;
  loadMore: () => void;
  select: (style: string | undefined) => void;
}

/** `known` plus any style of `posts` not in it yet. */
function withStylesOf(known: PublicStyle[], posts: PublicPost[]): PublicStyle[] {
  const added = new Map<string, PublicStyle>();
  for (const style of posts.flatMap((post) => post.styles)) {
    if (!known.some((seen) => seen.id === style.id)) {
      added.set(style.id, style);
    }
  }
  return added.size === 0 ? known : [...known, ...added.values()];
}

/** What the gallery shows: the posts so far, where the next page starts, and the style they are filtered to. */
interface View {
  posts: PublicPost[];
  cursor: string | undefined;
  style?: string | undefined;
}

/** `view` with the next page added at its foot. */
function withNextPage(view: View, page: PublicPostList | undefined): View {
  return { ...view, posts: [...view.posts, ...(page?.items ?? [])], cursor: page?.nextCursor };
}

/** A page, or undefined when asking failed. The page is itself undefined for an unknown slug. */
async function tryLoad(
  slug: string,
  cursor: string | undefined,
  style: string | undefined,
): Promise<{ page: PublicPostList | undefined } | undefined> {
  try {
    return { page: await loadPosts(slug, cursor, style) };
  } catch {
    return undefined;
  }
}

/**
 * The posts shown so far, "Ver mais" (the next page after the cursor, added in place), and the style
 * filter: choosing a style asks the API for that style's first page (`?style=`), "Todos" goes back to the
 * page the studio loaded with. An answer that arrives after another choice is dropped.
 */
function useNextPage(slug: string, initial: PublicPostList): NextPage {
  const [view, setView] = useState<View>(() => ({ posts: initial.items, cursor: initial.nextCursor }));
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const [focusId, setFocusId] = useState<string | undefined>();
  const [styles, setStyles] = useState(() => withStylesOf([], initial.items));
  const [filterFailed, setFilterFailed] = useState(false);
  // Counts the filter's changes, so a slow answer for an earlier choice is not shown.
  const choice = useRef(0);
  const { posts, cursor, style } = view;

  const load = useCallback(async () => {
    if (cursor === undefined) {
      return;
    }
    const mine = choice.current;
    setPending(true);
    setFailed(false);
    const answer = await tryLoad(slug, cursor, style);
    if (mine !== choice.current) {
      return;
    }
    setPending(false);
    const items = answer?.page?.items ?? [];
    setFailed(answer === undefined);
    setView((current) => (answer === undefined ? current : withNextPage(current, answer.page)));
    setFocusId(tilesOf(items)[0]?.post.id);
    setStyles((known) => (style === undefined ? withStylesOf(known, items) : known));
  }, [slug, cursor, style]);
  const loadMore = useCallback(() => {
    void load();
  }, [load]);
  const focused = useCallback(() => {
    setFocusId(undefined);
  }, []);

  const select = useCallback(
    async (next: string | undefined) => {
      choice.current += 1;
      const mine = choice.current;
      setFilterFailed(false);
      setFailed(false);
      setPending(false);
      const answer = next === undefined ? { page: initial } : await tryLoad(slug, undefined, next);
      if (mine !== choice.current) {
        return;
      }
      setFilterFailed(answer === undefined);
      if (answer !== undefined) {
        setView({ posts: answer.page?.items ?? [], cursor: answer.page?.nextCursor, style: next });
      }
    },
    [slug, initial],
  );
  const choose = useCallback(
    (next: string | undefined) => {
      // Picking a style is a view of it; going back to all the work is not.
      if (next !== undefined) {
        beacon(slug, { kind: "style_view", styleId: next });
      }
      void select(next);
    },
    [slug, select],
  );

  return { posts, cursor, pending, failed, focusId, style, styles, filterFailed, focused, loadMore, select: choose };
}

/**
 * The studio's work on `/{slug}`: each post's first image, newest first, linking to its page. "Ver mais"
 * adds the next page in place and moves focus to its first tile; the style chips above narrow it to one
 * style. Loaded after the hero, in its own chunk.
 * The caller leaves it out when there is nothing published: an empty state is for the owner, not a visitor.
 */
function Gallery({ slug, initial }: { slug: string; initial: PublicPostList }): ReactElement {
  const { posts, cursor, pending, failed, focusId, style, styles, filterFailed, focused, loadMore, select } =
    useNextPage(slug, initial);
  const columns = columnsOf(tilesOf(posts), useMediaQuery(WIDE) ? WIDE_COLUMNS : PHONE_COLUMNS);
  return (
    <section aria-labelledby="studio-gallery" className="flex flex-col gap-8">
      <h2 id="studio-gallery" className="sr-only">
        {m.studio_gallery_title()}
      </h2>
      {styles.length > 0 && (
        <div className="flex flex-col gap-2">
          <StyleChips styles={styles} value={style} onChange={select} />
          {filterFailed && <ErrorNote>{m.studio_gallery_filter_failed()}</ErrorNote>}
        </div>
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
          {failed && <ErrorNote>{m.studio_gallery_more_failed()}</ErrorNote>}
          <Button isPending={pending} onPress={loadMore}>
            {m.studio_gallery_more()}
          </Button>
        </div>
      )}
    </section>
  );
}

export { Gallery };
