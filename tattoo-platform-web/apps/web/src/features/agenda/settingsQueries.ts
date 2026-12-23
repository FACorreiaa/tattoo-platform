import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type AgendaSettings = components["schemas"]["AgendaSettings"];

async function fetchSettings(): Promise<AgendaSettings> {
  const { data, error, response } = await apiClient.GET("/agenda/settings");
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/settings", response, error);
  }
  return data;
}

/** The studio's booking settings, the owner's alone. Read as `artistsQuery` is: a save replaces all of them. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function agendaSettingsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["agenda-settings", studioSlug],
    queryFn: fetchSettings,
    retry: retryOnlyFailures,
    gcTime: 0,
    staleTime: Infinity,
  });
}

/** Saves what changed, over the settings as they are now: the API replaces them all, and another tab may have saved. */
async function saveAgendaSettings(changes: Partial<AgendaSettings>): Promise<AgendaSettings> {
  const current = await fetchSettings();
  const { data, error, response } = await apiClient.PUT("/agenda/settings", { body: { ...current, ...changes } });
  if (data === undefined) {
    throw new ApiFailureError("PUT /agenda/settings", response, error);
  }
  return data;
}

export type { AgendaSettings };
export { agendaSettingsQuery, saveAgendaSettings };
