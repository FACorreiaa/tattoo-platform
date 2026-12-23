import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { useDebouncedValue } from "@/lib/useDebouncedValue.ts";

import type { Client } from "./clientQueries.ts";
import { clientsQuery } from "./clientQueries.ts";

const SEARCH_DELAY_MS = 250;
/** Enough to find someone by a few letters of their name, few enough to read on a phone. */
const MAX_OPTIONS = 8;
const NOBODY: readonly Client[] = [];

/**
 * The clients that match `text`, from the same query as the list (`GET /clients?q=`, debounced). Nothing is asked
 * for while the text is blank, or is the name of the client already `chosen`.
 */
function useClientSearch(studioSlug: string, text: string, chosen: string | undefined): readonly Client[] {
  const search = useDebouncedValue(text.trim(), SEARCH_DELAY_MS);
  const { data } = useQuery({
    ...clientsQuery(studioSlug, search),
    enabled: search !== "" && search !== chosen,
    placeholderData: keepPreviousData,
  });
  return data?.items ?? NOBODY;
}

export { MAX_OPTIONS, useClientSearch };
