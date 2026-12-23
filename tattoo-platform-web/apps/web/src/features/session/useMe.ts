import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { components } from "@tp/api-client";
import { useCallback } from "react";

import { apiClient } from "@/lib/api.ts";

type Me = components["schemas"]["Me"];
type Studio = components["schemas"]["StudioSummary"];

/** A 401 is an answer, not a failure: the visitor is signed out. Anything else unexpected throws. */
type SessionState = { status: "signed-out" } | { status: "signed-in"; me: Me };

const ME_QUERY_KEY = ["me"] as const;
const UNAUTHORIZED = 401;

async function fetchMe(): Promise<SessionState> {
  const { data, response } = await apiClient.GET("/me");
  if (response.status === UNAUTHORIZED) {
    return { status: "signed-out" };
  }
  if (data === undefined) {
    throw new Error(`GET /me answered ${response.status}`);
  }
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

/**
 * Puts a studio's new name in the `/me` already held, so the menu, the switcher and the page titles change
 * with the save. Not a reload: one that failed would replace the page, and what is typed there, with the
 * session error.
 */
function useRenamed(): (slug: string, name: string) => void {
  const queryClient = useQueryClient();
  return useCallback(
    (slug: string, name: string) => {
      const named = (studio: Studio): Studio => (studio.slug === slug ? { ...studio, name } : studio);
      queryClient.setQueryData<SessionState>(ME_QUERY_KEY, (session) => {
        if (session?.status !== "signed-in") {
          return session;
        }
        const { me } = session;
        return {
          ...session,
          me: {
            ...me,
            activeTenant: me.activeTenant === null ? me.activeTenant : named(me.activeTenant),
            // oxlint-disable-next-line oxc/no-map-spread -- the cache is never changed in place
            memberships: me.memberships.map((membership) => ({ ...membership, tenant: named(membership.tenant) })),
          },
        };
      });
    },
    [queryClient],
  );
}

export type { Me, SessionState, Studio };
export { ME_QUERY_KEY, useMe, useRecheckSession, useRenamed };
