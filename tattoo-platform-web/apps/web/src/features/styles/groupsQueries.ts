import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type StyleGroup = components["schemas"]["StyleGroup"];
type StyleGroupList = components["schemas"]["StyleGroupList"];

function styleGroupsKey(studioSlug: string): readonly ["style-groups", string] {
  return ["style-groups", studioSlug];
}

/**
 * Every group of the studio with its values, the archived ones after the active ones, and the values
 * that belong to no group.
 */
async function fetchStyleGroups(): Promise<StyleGroupList> {
  const { data, error, response } = await apiClient.GET("/style-groups", { params: { query: { archived: true } } });
  if (data === undefined) {
    throw new ApiFailureError("GET /style-groups", response, error);
  }
  return data;
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function styleGroupsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: styleGroupsKey(studioSlug),
    queryFn: fetchStyleGroups,
    retry: retryOnlyFailures,
  });
}

async function createStyleGroup(name: string): Promise<StyleGroup> {
  const { data, error, response } = await apiClient.POST("/style-groups", { body: { name } });
  if (data === undefined) {
    throw new ApiFailureError("POST /style-groups", response, error);
  }
  return data;
}

async function updateStyleGroup(groupId: string, change: { name?: string; position?: number }): Promise<StyleGroup> {
  const { data, error, response } = await apiClient.PATCH("/style-groups/{groupId}", {
    params: { path: { groupId } },
    body: change,
  });
  if (data === undefined) {
    throw new ApiFailureError("PATCH /style-groups/{groupId}", response, error);
  }
  return data;
}

async function archiveStyleGroup(groupId: string): Promise<StyleGroup> {
  const { data, error, response } = await apiClient.POST("/style-groups/{groupId}/archive", {
    params: { path: { groupId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /style-groups/{groupId}/archive", response, error);
  }
  return data;
}

/** Brings an archived group back; 422 `too_many_style_groups` when 10 post groups are active. */
async function restoreStyleGroup(groupId: string): Promise<StyleGroup> {
  const { data, error, response } = await apiClient.POST("/style-groups/{groupId}/restore", {
    params: { path: { groupId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /style-groups/{groupId}/restore", response, error);
  }
  return data;
}

export type { StyleGroup, StyleGroupList };
export { archiveStyleGroup, createStyleGroup, restoreStyleGroup, styleGroupsKey, styleGroupsQuery, updateStyleGroup };
