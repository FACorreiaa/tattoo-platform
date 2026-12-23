import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";

import type { IntakeCounts, IntakeStatus, IntakeSummary } from "./intakeQueries.ts";
import { intakePagesQuery } from "./intakeQueries.ts";

interface IntakePages {
  /** The requests shown so far; undefined until the first page of this status is here. */
  items: readonly IntakeSummary[] | undefined;
  /** Kept from the last status while the next one's page is on its way. */
  counts: IntakeCounts | undefined;
  /** Why the list could not be loaded, while there is nothing to show. */
  error: unknown;
  retry: () => void;
  hasMore: boolean;
  isLoadingMore: boolean;
  /** The next page did not come; what was shown is still shown. */
  moreError: unknown;
  loadMore: () => void;
  /** The first request of the page just added: it takes focus, as in the public gallery. */
  focusId: string | undefined;
}

/** The requests with `status`, page by page: "Ver mais" adds the next one after the cursor, in place. */
function useIntakePages(studioSlug: string, status: IntakeStatus): IntakePages {
  const pages = useInfiniteQuery({ ...intakePagesQuery(studioSlug, status), placeholderData: keepPreviousData });
  const { data, error, fetchNextPage, isFetchNextPageError, isPlaceholderData, refetch } = pages;
  const [focusId, setFocusId] = useState<string>();
  const [shownStatus, setShownStatus] = useState(status);
  if (shownStatus !== status) {
    // The focus was for the page just added: coming back to that filter later must not take it again.
    setShownStatus(status);
    setFocusId(undefined);
  }
  useRecheckWhenLost(error);
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  const loadMore = useCallback(() => {
    void (async () => {
      const { data: loaded, isSuccess } = await fetchNextPage();
      if (isSuccess) {
        setFocusId(loaded.pages.at(-1)?.items[0]?.id);
      }
    })();
  }, [fetchNextPage]);
  return {
    items: isPlaceholderData ? undefined : data?.pages.flatMap((page) => page.items),
    counts: data?.pages.at(-1)?.counts,
    error: data === undefined ? error : undefined,
    retry,
    hasMore: pages.hasNextPage && !isPlaceholderData,
    isLoadingMore: pages.isFetchingNextPage,
    moreError: isFetchNextPageError ? error : undefined,
    loadMore,
    focusId,
  };
}

export type { IntakePages };
export { useIntakePages };
