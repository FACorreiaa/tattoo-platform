import type { InfiniteData, UseInfiniteQueryResult } from "@tanstack/react-query";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useCallback, useMemo, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";

import type { BusyBlock, TimeOffPage } from "./agendaQueries.ts";
import { timeOffPagesQuery } from "./agendaQueries.ts";

interface TimeOffPages {
  /** The artist's time off in the windows read so far; undefined until the first one is here. */
  blocks: readonly BusyBlock[] | undefined;
  /** The last window read: it has the studio's zone, and the end of the days shown. */
  last: TimeOffPage | undefined;
  isPending: boolean;
  /** Why the first window could not be read. */
  error: unknown;
  /** The next window did not come; what was shown is still shown. */
  moreError: unknown;
  isLoadingMore: boolean;
  loadMore: () => void;
  /** The first block the last press added: it takes focus. */
  focusId: string | undefined;
}

/** The artist's blocks, by start. One that crosses the edge of two windows is in both, and is listed once. */
function blocksOf(pages: readonly TimeOffPage[], artistId: string): BusyBlock[] {
  const byId = new Map(pages.flatMap(({ blocks }) => blocks).map((block) => [block.id, block]));
  return [...byId.values()].filter((block) => block.artistId === artistId);
}

/** What a query of the pages answers with, as far as loading one more needs it. */
type Answer = Pick<UseInfiniteQueryResult<InfiniteData<TimeOffPage>>, "data" | "isError">;

/**
 * Reads the page after the `count` there are. A page and a read of the whole list again cut each other short, so
 * one waits for the other: it is asked for once the list has been read, and asked for again when a change made
 * meanwhile (time off added or removed) had the list read in its place.
 */
async function loadPageAfter(
  count: number,
  { reading, next }: { reading: Promise<unknown> | undefined; next: () => Promise<Answer> },
): Promise<TimeOffPage[]> {
  await reading;
  let answer = await next();
  while (!answer.isError && (answer.data?.pages.length ?? 0) <= count) {
    // oxlint-disable-next-line no-await-in-loop -- one read at a time
    answer = await next();
  }
  return answer.data?.pages ?? [];
}

/** An artist's time off, six weeks at a time from now: `loadMore` adds the next six, in place. */
function useTimeOffPages(studioSlug: string, artistId: string): TimeOffPages {
  const { data, error, fetchNextPage, isFetchNextPageError, isPending, isRefetching, refetch } = useInfiniteQuery(
    timeOffPagesQuery(studioSlug),
  );
  const [focusId, setFocusId] = useState<string>();
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const moreError = isFetchNextPageError ? error : undefined;
  useRecheckWhenLost(moreError);
  const blocks = useMemo(() => data && blocksOf(data.pages, artistId), [artistId, data]);
  const count = data?.pages.length ?? 0;
  const loadMore = useCallback(() => {
    setIsLoadingMore(true);
    void (async () => {
      // `cancelRefetch: false` joins the read on its way instead of starting another.
      const reading = isRefetching ? refetch({ cancelRefetch: false }) : undefined;
      const pages = await loadPageAfter(count, { reading, next: fetchNextPage });
      const before = new Set(blocksOf(pages.slice(0, count), artistId).map(({ id }) => id));
      setFocusId(blocksOf(pages, artistId).find(({ id }) => !before.has(id))?.id);
      setIsLoadingMore(false);
    })();
  }, [artistId, count, fetchNextPage, isRefetching, refetch]);
  return {
    blocks,
    last: data?.pages.at(-1),
    isPending,
    error: data === undefined ? error : undefined,
    moreError,
    isLoadingMore,
    loadMore,
    focusId,
  };
}

export type { TimeOffPages };
export { useTimeOffPages };
