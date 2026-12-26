import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { portfolioFailureMessage, postsKey } from "@/features/portfolio/portfolioQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type InstagramConnection = components["schemas"]["InstagramConnection"];
type CrosspostView = components["schemas"]["CrosspostView"];
type Crosspost = components["schemas"]["Crosspost"];
type CrosspostError = NonNullable<Crosspost["errorCode"]>;

/** The id of the card's heading on the studio page, for a link to it. */
const INSTAGRAM_ID = "instagram";
/** How often a post on its way is asked about: at first, and once it is slow (a daily limit takes hours). */
const LOOK_MS = 3000;
const LOOK_SLOW_MS = 30_000;
const QUICK_LOOKS = 40;

async function fetchInstagram(): Promise<InstagramConnection> {
  const { data, error, response } = await apiClient.GET("/studio/instagram");
  if (data === undefined) {
    throw new ApiFailureError("GET /studio/instagram", response, error);
  }
  return data;
}

/** The studio's Instagram, as it is stored: Instagram is not asked. The owner's alone. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function instagramQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["instagram-connection", studioSlug],
    queryFn: fetchInstagram,
    retry: retryOnlyFailures,
  });
}

/** Where to send the browser: an address good once, and for ten minutes. */
async function startInstagram(): Promise<string> {
  const { data, error, response } = await apiClient.POST("/studio/instagram/connect");
  if (data === undefined) {
    throw new ApiFailureError("POST /studio/instagram/connect", response, error);
  }
  return data.url;
}

async function disconnectInstagram(): Promise<void> {
  const { error, response } = await apiClient.DELETE("/studio/instagram");
  if (!response.ok) {
    throw new ApiFailureError("DELETE /studio/instagram", response, error);
  }
}

async function fetchCrosspost(postId: string): Promise<CrosspostView> {
  const { data, error, response } = await apiClient.GET("/posts/{postId}/instagram", { params: { path: { postId } } });
  if (data === undefined) {
    throw new ApiFailureError("GET /posts/{postId}/instagram", response, error);
  }
  return data;
}

/**
 * Whether a post can go to Instagram, and what became of it. Under the studio's posts, so that saving a post asks
 * again: other photos may not fit. While it is on its way it looks again by itself.
 */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function crosspostQuery(studioSlug: string, postId: string) {
  return queryOptions({
    queryKey: [...postsKey(studioSlug), "instagram", postId],
    queryFn: () => fetchCrosspost(postId),
    retry: retryOnlyFailures,
    refetchInterval: ({ state }) => {
      if (state.data?.crosspost?.state !== "sending") {
        return false;
      }
      return state.dataUpdateCount < QUICK_LOOKS ? LOOK_MS : LOOK_SLOW_MS;
    },
  });
}

async function sendToInstagram(postId: string, caption: string): Promise<CrosspostView> {
  const { data, error, response } = await apiClient.POST("/posts/{postId}/instagram", {
    params: { path: { postId } },
    body: { caption },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /posts/{postId}/instagram", response, error);
  }
  return data;
}

/** The refusals that say the post, or the connection, is not what the page shows any more. */
const CHANGED: Readonly<Record<string, () => string>> = {
  instagram_off: () => m.instagram_changed(),
  instagram_not_connected: () => m.instagram_changed(),
  instagram_needs_reauth: () => m.instagram_changed(),
  already_crossposted: () => m.instagram_already_sent(),
  post_not_published: () => m.instagram_post_not_published(),
  aspect_unsupported: () => m.instagram_changed(),
  aspect_mixed: () => m.instagram_changed(),
};

function isOutdated(error: unknown): boolean {
  return (codeOf(error) ?? "") in CHANGED;
}

/** Why a post was not sent, in words. */
function crosspostFailureMessage(error: unknown): string {
  const code = codeOf(error) ?? "";
  if (code === "invalid_caption") {
    return m.instagram_error_caption();
  }
  return CHANGED[code]?.() ?? portfolioFailureMessage(error, () => m.instagram_send_failed());
}

/** Why Instagram did not publish it, in words. */
const CROSSPOST_ERRORS: Readonly<Record<CrosspostError, () => string>> = {
  check_instagram: () => m.instagram_failed_check(),
  not_connected: () => m.instagram_failed_not_connected(),
  post_not_published: () => m.instagram_failed_unpublished(),
  no_permission: () => m.instagram_failed_permission(),
  restricted: () => m.instagram_failed_restricted(),
  caption: () => m.instagram_failed_caption(),
  photo: () => m.instagram_failed_photo(),
  not_ready: () => m.instagram_failed_not_ready(),
  refused: () => m.instagram_failed_refused(),
};

export type { Crosspost, CrosspostView, InstagramConnection };
export {
  CROSSPOST_ERRORS,
  crosspostFailureMessage,
  crosspostQuery,
  disconnectInstagram,
  INSTAGRAM_ID,
  instagramQuery,
  isOutdated,
  sendToInstagram,
  startInstagram,
};
