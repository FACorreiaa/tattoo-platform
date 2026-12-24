import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type IntakeRules = components["schemas"]["IntakeRules"];
type IntakeRulesInput = components["schemas"]["IntakeRulesInput"];

async function fetchRules(): Promise<IntakeRules> {
  const { data, error, response } = await apiClient.GET("/intake/rules");
  if (data === undefined) {
    throw new ApiFailureError("GET /intake/rules", response, error);
  }
  return data;
}

/** Replaces every rule of the studio: what `input` leaves out is gone. */
async function saveRules(input: IntakeRulesInput): Promise<IntakeRules> {
  const { data, error, response } = await apiClient.PUT("/intake/rules", { body: input });
  if (data === undefined) {
    throw new ApiFailureError("PUT /intake/rules", response, error);
  }
  return data;
}

/**
 * The rules, for the form to start from. Never from the cache: a save sends all of them, so it must not send back
 * what an earlier visit read. Never again while the form is open: what is typed there is newer.
 */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function rulesQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["intake-rules", studioSlug],
    queryFn: fetchRules,
    retry: retryOnlyFailures,
    gcTime: 0,
    staleTime: Infinity,
  });
}

export type { IntakeRules, IntakeRulesInput };
export { fetchRules, rulesQuery, saveRules };
