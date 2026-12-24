import type { QueryClient } from "@tanstack/react-query";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import type { Appointment } from "./agendaQueries.ts";
import type { Zone } from "./answerNotes.ts";
import type { Pressed } from "./requestFate.ts";
import { fateAfter } from "./requestFate.ts";
import { sessionQuery } from "./sessionQueries.ts";
import type { Fate } from "./useSaid.ts";

/** What became of the request, after an answer that failed; undefined while it still waits for one. */
type FateOf = (requestId: string, error: Error, pressed: Pressed) => Promise<Fate | undefined>;

async function readNow(
  queryClient: QueryClient,
  studioSlug: string,
  requestId: string,
): Promise<Appointment | undefined> {
  const query = sessionQuery(studioSlug, requestId);
  // One that is on its way already may have been answered before the request changed.
  await queryClient.cancelQueries({ queryKey: query.queryKey });
  try {
    // Without a connection it fails, and does not wait for one: somebody is waiting to be told.
    return await queryClient.query({ ...query, staleTime: 0, networkMode: "always" });
  } catch {
    return undefined;
  }
}

/** Reads a request again after an answer that failed, to tell what became of it. */
function useRequestFate(studioSlug: string, { timeZone, today }: Zone): FateOf {
  const queryClient = useQueryClient();
  return useCallback(
    (requestId, error, pressed) =>
      fateAfter(error, { pressed, read: () => readNow(queryClient, studioSlug, requestId), zone: { timeZone, today } }),
    [queryClient, studioSlug, timeZone, today],
  );
}

export type { FateOf };
export { useRequestFate };
