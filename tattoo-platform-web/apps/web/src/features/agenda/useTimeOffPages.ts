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

/** An artist's time off, six weeks at a time from now: `loadMore` adds the next six, in place. */
function useTimeOffPages(studioSlug: string, artistId: string): TimeOffPages {
  const { data, error, fetchNextPage, isFetchNextPageError, isFetchingNextPage, isPending } = useInfiniteQuery(
    timeOffPagesQuery(studioSlug),
  );
  const [focusId, setFocusId] = useState<string>();
  const moreError = isFetchNextPageError ? error : undefined;
  useRecheckWhenLost(moreError);
  const blocks = useMemo(() => data && blocksOf(data.pages, artistId), [artistId, data]);
  const loadMore = useCallback(() => {
    const before = new Set(blocks?.map(({ id }) => id));
    void (async () => {
      const { data: loaded } = await fetchNextPage();
      setFocusId(blocksOf(loaded?.pages ?? [], artistId).find(({ id }) => !before.has(id))?.id);
    })();
  }, [artistId, blocks, fetchNextPage]);
  return {
    blocks,
    last: data?.pages.at(-1),
    isPending,
    error: data === undefined ? error : undefined,
    moreError,
    isLoadingMore: isFetchingNextPage,
    loadMore,
    focusId,
  };
}

export type { TimeOffPages };
export { useTimeOffPages };
