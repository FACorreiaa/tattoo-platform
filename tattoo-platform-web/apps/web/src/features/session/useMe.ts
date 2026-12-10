import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { components } from "@tp/api-client";
import { useCallback } from "react";

import { apiClient, setActiveTenantId } from "@/lib/api.ts";

type Me = components["schemas"]["Me"];
type Studio = components["schemas"]["PublicStudio"];

/** A 401 is an answer, not a failure: the visitor is signed out. Anything else unexpected throws. */
type SessionState = { status: "signed-out" } | { status: "signed-in"; me: Me };

const ME_QUERY_KEY = ["me"] as const;
const UNAUTHORIZED = 401;

async function fetchMe(): Promise<SessionState> {
  const { data, response } = await apiClient.GET("/me");
  if (response.status === UNAUTHORIZED) {
    setActiveTenantId(undefined);
    return { status: "signed-out" };
  }
  if (data === undefined) {
    throw new Error(`GET /me answered ${response.status}`);
  }
  // Every request from now on names the studio this page shows (the stale-tab guard).
  setActiveTenantId(data.activeTenantId ?? undefined);
  return { status: "signed-in", me: data };
}

/** The signed-in user, their active studio and memberships, from `GET /me`. */
function useMe(): UseQueryResult<SessionState> {
  return useQuery({ queryKey: ME_QUERY_KEY, queryFn: fetchMe });
}

/** Reloads `/me`, after something suggests the session or its active studio changed; the gate then decides. */
function useRecheckSession(): () => void {
  const queryClient = useQueryClient();
  return useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
  }, [queryClient]);
}

export type { Me, SessionState, Studio };
export { ME_QUERY_KEY, useMe, useRecheckSession };
