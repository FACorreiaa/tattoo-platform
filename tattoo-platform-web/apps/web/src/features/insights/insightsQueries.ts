import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type ClientInsights = components["schemas"]["ClientInsights"];
type ClientStyleViews = components["schemas"]["ClientStyleViews"];
type EngagementStatus = components["schemas"]["EngagementStatus"];

/** Where a client stands, in words: the engagement job works it out nightly from what they view. */
const ENGAGEMENT_LABELS: Readonly<Record<EngagementStatus, () => string>> = {
  never: () => m.client_engagement_never(),
  new: () => m.client_engagement_new(),
  active: () => m.client_engagement_active(),
  fading: () => m.client_engagement_fading(),
  lost: () => m.client_engagement_lost(),
};

/** Whether the client agreed to share what they view; `unasked` until they open a personal link and answer. */
const INSIGHTS_CONSENT_LABELS: Readonly<Record<ClientInsights["consent"], () => string>> = {
  granted: () => m.client_insights_consent_granted(),
  withdrawn: () => m.client_insights_consent_withdrawn(),
  unasked: () => m.client_insights_consent_unasked(),
};

async function fetchClientInsights(clientId: string): Promise<ClientInsights> {
  const { data, error, response } = await apiClient.GET("/clients/{clientId}/insights", {
    params: { path: { clientId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /clients/{clientId}/insights", response, error);
  }
  return data;
}

/** Every insights key of one studio starts with these two. */
function insightsKey(studioSlug: string): readonly ["insights", string] {
  return ["insights", studioSlug];
}

/** One client's engagement and the styles they view. Staff only: never ask as a guest. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function clientInsightsQuery(studioSlug: string, clientId: string) {
  return queryOptions({
    queryKey: [...insightsKey(studioSlug), "client", clientId],
    queryFn: () => fetchClientInsights(clientId),
    retry: retryOnlyFailures,
  });
}

export type { ClientInsights, ClientStyleViews, EngagementStatus };
export { clientInsightsQuery, ENGAGEMENT_LABELS, INSIGHTS_CONSENT_LABELS, insightsKey };
