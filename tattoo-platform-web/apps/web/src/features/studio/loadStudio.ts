import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";

type PublicStudio = components["schemas"]["PublicStudio"];
type StudioLookup = { found: true; studio: PublicStudio } | { found: false };

const NOT_FOUND = 404;

/** `GET /public/studios/{slug}`. An unknown slug is an answer; anything else unexpected throws. */
async function loadStudio(slug: string): Promise<StudioLookup> {
  const { data, response } = await apiClient.GET("/public/studios/{slug}", { params: { path: { slug } } });
  if (response.status === NOT_FOUND) {
    return { found: false };
  }
  if (data === undefined) {
    throw new Error(`GET /public/studios/${slug} answered ${response.status}`);
  }
  return { found: true, studio: data };
}

export type { PublicStudio, StudioLookup };
export { loadStudio };
