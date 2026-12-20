import { queryOptions, useQueryClient } from "@tanstack/react-query";
import type { components } from "@tp/api-client";
import { useCallback, useEffect, useRef } from "react";

import { failureMessage } from "@/features/clients/clientQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, isStudioSwitch, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type Campaign = components["schemas"]["Campaign"];
type CampaignChannel = components["schemas"]["CampaignChannel"];
type CampaignInput = components["schemas"]["CampaignInput"];
type CampaignKind = components["schemas"]["CampaignKind"];
type CampaignMessage = components["schemas"]["CampaignMessage"];
type CampaignPreview = components["schemas"]["CampaignPreview"];
type CampaignTemplate = components["schemas"]["CampaignTemplate"];
type MessageStatus = "sent" | "skipped";

/** The kinds and channels, in the order the composer offers them. */
const KINDS: readonly CampaignKind[] = ["promo", "promo_reminder", "new_post", "guest_spot"];
const CHANNELS: readonly CampaignChannel[] = ["email", "whatsapp"];

const KIND_LABELS: Readonly<Record<CampaignKind, () => string>> = {
  promo: () => m.campaign_kind_promo(),
  promo_reminder: () => m.campaign_kind_promo_reminder(),
  new_post: () => m.campaign_kind_new_post(),
  guest_spot: () => m.campaign_kind_guest_spot(),
};

const CHANNEL_LABELS: Readonly<Record<CampaignChannel, () => string>> = {
  email: () => m.campaign_channel_email(),
  whatsapp: () => m.campaign_channel_whatsapp(),
};

/** What to say for the refusals only campaign operations get; the client refusals come from `failureMessage`. */
const CAMPAIGN_REFUSALS: Readonly<Record<string, () => string>> = {
  campaign_not_found: () => m.campaign_not_found(),
  campaign_already_sent: () => m.campaign_already_sent(),
  spot_not_announceable: () => m.campaign_error_spot(),
  // A tier of the audience was set to 0% after the save: the preview and the send refuse it.
  discount_placeholder_needs_discount: () => m.campaign_error_discount_placeholder(),
  message_not_found: () => m.queue_message_not_found(),
  consent_withdrawn: () => m.queue_consent_withdrawn(),
};

/** What to say for a refusal of a campaign operation (a guest's 403 included); `fallback` for the rest. */
function campaignFailureMessage(error: unknown, fallback: () => string): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : CAMPAIGN_REFUSALS[code];
  return say === undefined ? failureMessage(error, fallback) : say();
}

/** Refusals that mean a queued message is no longer the card's to handle: someone else did, or it is gone. */
const MOVED_ON: ReadonlySet<string> = new Set(["message_not_queued", "message_not_found"]);

/** True when a mark failed because the message was already handled or no longer exists: move on. */
function movedOn(error: Error): boolean {
  return MOVED_ON.has(codeOf(error) ?? "");
}

/**
 * What a failed mark, or a failed open of a `{page}` message, says on its card; undefined when the queue
 * moves on or the studio was switched. `fallback` is for a failure with no words of its own.
 */
function markRefusal(error: Error | null, fallback: () => string = () => m.queue_mark_failed()): string | undefined {
  if (error === null || movedOn(error) || isStudioSwitch(error)) {
    return undefined;
  }
  return campaignFailureMessage(error, fallback);
}

/** Every campaign key starts with these two, so a write refreshes one studio's campaigns at once. */
function campaignsKey(studioSlug: string): readonly ["campaigns", string] {
  return ["campaigns", studioSlug];
}

async function fetchCampaigns(): Promise<Campaign[]> {
  const { data, error, response } = await apiClient.GET("/campaigns");
  if (data === undefined) {
    throw new ApiFailureError("GET /campaigns", response, error);
  }
  return data.items;
}

async function fetchCampaign(campaignId: string): Promise<Campaign> {
  const { data, error, response } = await apiClient.GET("/campaigns/{campaignId}", {
    params: { path: { campaignId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /campaigns/{campaignId}", response, error);
  }
  return data;
}

async function fetchPreview(campaignId: string): Promise<CampaignPreview> {
  const { data, error, response } = await apiClient.GET("/campaigns/{campaignId}/preview", {
    params: { path: { campaignId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /campaigns/{campaignId}/preview", response, error);
  }
  return data;
}

async function fetchQueue(campaignId: string): Promise<CampaignMessage[]> {
  const { data, error, response } = await apiClient.GET("/campaigns/{campaignId}/queue", {
    params: { path: { campaignId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /campaigns/{campaignId}/queue", response, error);
  }
  return data.items;
}

async function fetchDefaults(kind: CampaignKind, channel: CampaignChannel): Promise<CampaignTemplate> {
  const { data, error, response } = await apiClient.GET("/campaigns/defaults", {
    params: { query: { kind, channel } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /campaigns/defaults", response, error);
  }
  return data;
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function campaignsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...campaignsKey(studioSlug), "list"],
    queryFn: fetchCampaigns,
    retry: retryOnlyFailures,
  });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function campaignQuery(studioSlug: string, campaignId: string) {
  return queryOptions({
    queryKey: [...campaignsKey(studioSlug), "detail", campaignId],
    queryFn: () => fetchCampaign(campaignId),
    retry: retryOnlyFailures,
  });
}

/** Who a send would reach now. Read again after every save, since any field can change it. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function previewQuery(studioSlug: string, campaignId: string) {
  return queryOptions({
    queryKey: [...campaignsKey(studioSlug), "preview", campaignId],
    queryFn: () => fetchPreview(campaignId),
    retry: retryOnlyFailures,
  });
}

/**
 * The queue as it stood when the page opened. It is not read again while the member works through it,
 * so a card never jumps (the cards already handled are tracked on the page), and it is dropped when the
 * page closes, so the next visit reads it afresh.
 */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function queueQuery(studioSlug: string, campaignId: string) {
  return queryOptions({
    queryKey: ["campaign-queue", studioSlug, campaignId],
    queryFn: () => fetchQueue(campaignId),
    retry: retryOnlyFailures,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
}

/** The starting text of a kind and channel, in the studio's language. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function defaultsQuery(studioSlug: string, kind: CampaignKind, channel: CampaignChannel) {
  return queryOptions({
    queryKey: [...campaignsKey(studioSlug), "defaults", kind, channel],
    queryFn: () => fetchDefaults(kind, channel),
    retry: retryOnlyFailures,
    staleTime: Number.POSITIVE_INFINITY,
  });
}

/** Creates the draft, or replaces its fields when `campaignId` is given. */
async function saveCampaign(input: CampaignInput, campaignId?: string): Promise<Campaign> {
  const answer =
    campaignId === undefined
      ? await apiClient.POST("/campaigns", { body: input })
      : await apiClient.PUT("/campaigns/{campaignId}", { params: { path: { campaignId } }, body: input });
  if (answer.data === undefined) {
    throw new ApiFailureError("saving a campaign", answer.response, answer.error);
  }
  return answer.data;
}

async function sendCampaign(campaignId: string): Promise<Campaign> {
  const { data, error, response } = await apiClient.POST("/campaigns/{campaignId}/send", {
    params: { path: { campaignId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /campaigns/{campaignId}/send", response, error);
  }
  return data;
}

async function markMessage(messageId: string, status: MessageStatus): Promise<void> {
  const { error, response } = await apiClient.POST("/campaign-messages/{messageId}/status", {
    params: { path: { messageId } },
    body: { status },
  });
  if (!response.ok) {
    throw new ApiFailureError("POST /campaign-messages/{messageId}/status", response, error);
  }
}

/**
 * The `wa.me` link of a queued message whose text uses `{page}`. Every call mints a new personal link for
 * the client, so ask once per press and never retry by itself.
 */
async function openMessage(campaignId: string, messageId: string): Promise<string> {
  const { data, error, response } = await apiClient.POST("/campaigns/{campaignId}/messages/{messageId}/open", {
    params: { path: { campaignId, messageId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /campaigns/{campaignId}/messages/{messageId}/open", response, error);
  }
  return data.waLink;
}

/**
 * An email campaign's messages are sent in the background after the send, usually within seconds. Its
 * counts are read again now and after each of these delays, so the summary catches up without a reload.
 */
const FIRST_FOLLOW_UP_MS = 2000;
const LAST_FOLLOW_UP_MS = 6000;
const SEND_FOLLOW_UPS_MS: readonly number[] = [FIRST_FOLLOW_UP_MS, LAST_FOLLOW_UP_MS];

/** Refreshes one studio's campaigns now and after the background sends; the later ones stop on unmount. */
function useRefreshCampaigns(studioSlug: string): () => void {
  const queryClient = useQueryClient();
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());
  useEffect(() => {
    const pending = timers.current;
    return () => {
      for (const timer of pending) {
        clearTimeout(timer);
      }
      pending.clear();
    };
  }, []);
  return useCallback(() => {
    const refresh = (): void => {
      void queryClient.invalidateQueries({ queryKey: campaignsKey(studioSlug) });
    };
    refresh();
    for (const delay of SEND_FOLLOW_UPS_MS) {
      const timer = setTimeout(() => {
        timers.current.delete(timer);
        refresh();
      }, delay);
      timers.current.add(timer);
    }
  }, [queryClient, studioSlug]);
}

export type {
  Campaign,
  CampaignChannel,
  CampaignInput,
  CampaignKind,
  CampaignMessage,
  CampaignPreview,
  CampaignTemplate,
  MessageStatus,
};
export {
  campaignFailureMessage,
  campaignQuery,
  campaignsKey,
  campaignsQuery,
  CHANNEL_LABELS,
  CHANNELS,
  defaultsQuery,
  KIND_LABELS,
  KINDS,
  markMessage,
  markRefusal,
  movedOn,
  openMessage,
  previewQuery,
  queueQuery,
  saveCampaign,
  sendCampaign,
  useRefreshCampaigns,
};
