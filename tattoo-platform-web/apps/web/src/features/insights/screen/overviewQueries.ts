import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { insightsKey } from "@/features/insights/insightsQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type InsightsOverview = components["schemas"]["InsightsOverview"];
type InsightsMonth = components["schemas"]["InsightsMonth"];
type TopStyle = components["schemas"]["TopStyle"];
type TopPost = components["schemas"]["TopPost"];
type EngagementItem = components["schemas"]["EngagementItem"];
/** How `listEngagement` ranks: highest score first, lowest first, or the fading clients, latest seen first. */
type EngagementOrder = "most" | "least" | "fading";

/** The fading list shows the API's default of 20; the two rankings show ten each. */
const FADING_LIMIT = 20;
const RANKING_LIMIT = 10;

async function fetchOverview(): Promise<InsightsOverview> {
  const { data, error, response } = await apiClient.GET("/insights/overview");
  if (data === undefined) {
    throw new ApiFailureError("GET /insights/overview", response, error);
  }
  return data;
}

async function fetchEngagement(order: EngagementOrder, limit: number): Promise<EngagementItem[]> {
  const { data, error, response } = await apiClient.GET("/insights/engagement", {
    params: { query: { order, limit } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /insights/engagement", response, error);
  }
  return data.items;
}

/** The studio's months by status and its most viewed styles and posts. Staff only: never ask as a guest. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function overviewQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...insightsKey(studioSlug), "overview"],
    queryFn: fetchOverview,
    retry: retryOnlyFailures,
  });
}

/** The studio's clients ranked by engagement. Staff only. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function engagementQuery(studioSlug: string, order: EngagementOrder) {
  const limit = order === "fading" ? FADING_LIMIT : RANKING_LIMIT;
  return queryOptions({
    queryKey: [...insightsKey(studioSlug), "engagement", order],
    queryFn: () => fetchEngagement(order, limit),
    retry: retryOnlyFailures,
  });
}

export type { EngagementItem, EngagementOrder, InsightsMonth, InsightsOverview, TopPost, TopStyle };
export { engagementQuery, overviewQuery };
