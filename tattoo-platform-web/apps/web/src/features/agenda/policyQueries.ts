import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type Policies = components["schemas"]["StudioPolicies"];
type PolicyChanges = Partial<Omit<Policies, "version">>;

async function fetchPolicies(): Promise<Policies> {
  const { data, error, response } = await apiClient.GET("/agenda/policies");
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/policies", response, error);
  }
  return data;
}

/** The studio's policies, for a form to start from: never from the cache, and never again while it is open. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function policiesQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["agenda-policies", studioSlug],
    queryFn: fetchPolicies,
    retry: retryOnlyFailures,
    gcTime: 0,
    staleTime: Infinity,
  });
}

/**
 * Saves what changed, over the policies as they are now: the API replaces them all, and another tab may have saved.
 * Every save is a new version, which a client accepts by its number, so one that changes nothing is not sent.
 */
async function savePolicies(changes: PolicyChanges): Promise<Policies> {
  const current = await fetchPolicies();
  const { version: _version, ...inForce } = current;
  const body = { ...inForce, ...changes };
  if (JSON.stringify(body) === JSON.stringify(inForce)) {
    return current;
  }
  const { data, error, response } = await apiClient.PUT("/agenda/policies", { body });
  if (data === undefined) {
    throw new ApiFailureError("PUT /agenda/policies", response, error);
  }
  return data;
}

export type { Policies, PolicyChanges };
export { policiesQuery, savePolicies };
