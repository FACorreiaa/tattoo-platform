import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type StudioProfile = components["schemas"]["StudioProfile"];
type StudioProfileInput = components["schemas"]["StudioProfileInput"];
type StudioLink = components["schemas"]["StudioLink"];
type LinkKind = StudioLink["kind"];

const MAX_NAME = 80;
const MAX_BIO = 600;
const MAX_LINKS = 5;
const LINK_KINDS: readonly LinkKind[] = ["instagram", "tiktok", "website", "email"];
const LINK_INDEX = /links\[(?<index>\d+)\]/u;

/**
 * A 422 `invalid_link`: the API's message names the link as `links[i]`, which is the one place the console
 * reads a message, to mark that link's field. Clients still switch on `code`.
 */
class LinkRefusedError extends ApiFailureError {
  public override name = "LinkRefusedError";
  public readonly index: number | undefined;

  public constructor(response: Response, error: unknown) {
    super("PUT /studio/profile", response, error);
    const message = typeof error === "object" && error !== null && "message" in error ? String(error.message) : "";
    const index = LINK_INDEX.exec(message)?.groups?.["index"];
    this.index = index === undefined ? undefined : Number(index);
  }
}

async function fetchProfile(): Promise<StudioProfile> {
  const { data, error, response } = await apiClient.GET("/studio/profile");
  if (data === undefined) {
    throw new ApiFailureError("GET /studio/profile", response, error);
  }
  return data;
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function profileQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["profile", studioSlug],
    queryFn: fetchProfile,
    retry: retryOnlyFailures,
  });
}

/** Replaces the whole profile: a logo or cover sent as null is cleared, so the current ones are always sent. */
async function saveProfile(input: StudioProfileInput): Promise<StudioProfile> {
  const { data, error, response } = await apiClient.PUT("/studio/profile", { body: input });
  if (data !== undefined) {
    return data;
  }
  const isLink = typeof error === "object" && error !== null && "code" in error && error.code === "invalid_link";
  throw isLink ? new LinkRefusedError(response, error) : new ApiFailureError("PUT /studio/profile", response, error);
}

export type { LinkKind, StudioLink, StudioProfile, StudioProfileInput };
export { LINK_KINDS, LinkRefusedError, MAX_BIO, MAX_LINKS, MAX_NAME, profileQuery, saveProfile };
