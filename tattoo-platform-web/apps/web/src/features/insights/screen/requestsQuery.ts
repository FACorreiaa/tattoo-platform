import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { insightsKey } from "@/features/insights/insightsQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type InsightsRequests = components["schemas"]["InsightsRequests"];

async function fetchRequests(): Promise<InsightsRequests> {
  const { data, error, response } = await apiClient.GET("/insights/requests");
  if (data === undefined) {
    throw new ApiFailureError("GET /insights/requests", response, error);
  }
  return data;
}

/** What became of the studio's tattoo requests over the last twelve months. Staff only: never ask as a guest. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function requestsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...insightsKey(studioSlug), "requests"],
    queryFn: fetchRequests,
    retry: retryOnlyFailures,
  });
}

export type { InsightsRequests };
export { requestsQuery };
