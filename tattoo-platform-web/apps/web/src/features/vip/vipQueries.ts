import { queryOptions, useQueryClient } from "@tanstack/react-query";
import type { components } from "@tp/api-client";
import { useCallback, useEffect, useRef } from "react";

import { clientsKey, failureMessage } from "@/features/clients/clientQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type ClientEvent = components["schemas"]["ClientEvent"];
type ClientEventInput = components["schemas"]["ClientEventInput"];
type ClientEventKind = components["schemas"]["ClientEventKind"];
type ClientEventList = components["schemas"]["ClientEventList"];
type ClientScore = components["schemas"]["ClientScore"];
type ScoreComponents = components["schemas"]["ScoreComponents"];
type VipDistribution = components["schemas"]["VipDistribution"];
type VipRanking = components["schemas"]["VipRanking"];
type VipRankingEntry = components["schemas"]["VipRankingEntry"];
type VipTier = components["schemas"]["VipTier"];
type VipTierInput = components["schemas"]["VipTierInput"];
type VipTierList = components["schemas"]["VipTierList"];
type RankingView = "active" | "tattooed";

/** The API's ceiling on tiers (rank 1 to 4, one DESIGN.md token each). */
const MAX_TIERS = 4;

/** The activity kinds, in the order the record form offers them. */
const EVENT_KINDS: readonly ClientEventKind[] = ["session", "booking_kept", "shop_purchase", "reply"];

const KIND_LABELS: Readonly<Record<ClientEventKind, () => string>> = {
  session: () => m.event_kind_session(),
  booking_kept: () => m.event_kind_booking_kept(),
  shop_purchase: () => m.event_kind_shop_purchase(),
  reply: () => m.event_kind_reply(),
};

/** The kinds that carry what the client paid; the others must send no value. */
function takesValue(kind: ClientEventKind): boolean {
  return kind === "session" || kind === "shop_purchase";
}

/** What to say for the refusals only VIP operations get; the client refusals come from `failureMessage`. */
const VIP_REFUSALS: Readonly<Record<string, () => string>> = {
  event_not_found: () => m.event_not_found(),
  already_voided: () => m.already_voided(),
  invalid_event_kind: () => m.invalid_event_kind(),
  invalid_tiers: () => m.invalid_tiers(),
  owner_only: () => m.owner_only(),
};

/** What to say for a refusal of a VIP operation (a guest's 403 included); `fallback` for the rest. */
function vipFailureMessage(error: unknown, fallback: () => string): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : VIP_REFUSALS[code];
  return say === undefined ? failureMessage(error, fallback) : say();
}

/** Every VIP key starts with these two, so a change invalidates one studio's ranking, tiers and counts. */
function vipKey(studioSlug: string): readonly ["vip", string] {
  return ["vip", studioSlug];
}

async function fetchEvents(clientId: string): Promise<ClientEventList> {
  const { data, error, response } = await apiClient.GET("/clients/{clientId}/events", {
    params: { path: { clientId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /clients/{clientId}/events", response, error);
  }
  return data;
}

async function fetchScore(clientId: string): Promise<ClientScore> {
  const { data, error, response } = await apiClient.GET("/clients/{clientId}/score", {
    params: { path: { clientId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /clients/{clientId}/score", response, error);
  }
  return data;
}

async function fetchRanking(view: RankingView): Promise<VipRanking> {
  const { data, error, response } = await apiClient.GET("/vip/ranking", { params: { query: { view } } });
  if (data === undefined) {
    throw new ApiFailureError("GET /vip/ranking", response, error);
  }
  return data;
}

async function fetchDistribution(): Promise<VipDistribution> {
  const { data, error, response } = await apiClient.GET("/vip/distribution");
  if (data === undefined) {
    throw new ApiFailureError("GET /vip/distribution", response, error);
  }
  return data;
}

async function fetchTiers(): Promise<VipTier[]> {
  const { data, error, response } = await apiClient.GET("/vip/tiers");
  if (data === undefined) {
    throw new ApiFailureError("GET /vip/tiers", response, error);
  }
  return data.items;
}

// Events and the score sit under the client keys: a write to the client refreshes them with the rest.
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function eventsQuery(studioSlug: string, clientId: string) {
  return queryOptions({
    queryKey: [...clientsKey(studioSlug), "events", clientId],
    queryFn: () => fetchEvents(clientId),
    retry: retryOnlyFailures,
  });
}

/** Staff only: never ask as a guest. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function scoreQuery(studioSlug: string, clientId: string) {
  return queryOptions({
    queryKey: [...clientsKey(studioSlug), "score", clientId],
    queryFn: () => fetchScore(clientId),
    retry: retryOnlyFailures,
  });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function rankingQuery(studioSlug: string, view: RankingView) {
  return queryOptions({
    queryKey: [...vipKey(studioSlug), "ranking", view],
    queryFn: () => fetchRanking(view),
    retry: retryOnlyFailures,
  });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function distributionQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...vipKey(studioSlug), "distribution"],
    queryFn: fetchDistribution,
    retry: retryOnlyFailures,
  });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function tiersQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...vipKey(studioSlug), "tiers"],
    queryFn: fetchTiers,
    retry: retryOnlyFailures,
  });
}

async function recordEvent(clientId: string, body: ClientEventInput): Promise<ClientEvent> {
  const { data, error, response } = await apiClient.POST("/clients/{clientId}/events", {
    params: { path: { clientId } },
    body,
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /clients/{clientId}/events", response, error);
  }
  return data;
}

async function voidEvent(clientId: string, eventId: string): Promise<undefined> {
  const { error, response } = await apiClient.POST("/clients/{clientId}/events/{eventId}/void", {
    params: { path: { clientId, eventId } },
  });
  if (!response.ok) {
    throw new ApiFailureError("POST /clients/{clientId}/events/{eventId}/void", response, error);
  }
  return undefined;
}

async function saveTiers(tiers: VipTierInput[]): Promise<VipTier[]> {
  const { data, error, response } = await apiClient.PUT("/vip/tiers", { body: { tiers } });
  if (data === undefined) {
    throw new ApiFailureError("PUT /vip/tiers", response, error);
  }
  return data.items;
}

/**
 * The API works scores and tiers out again in the background after a write, usually within a second.
 * The ledger is read again at once; scores, badges, the ranking and the counts once more after each of
 * these delays, so the page catches up without a reload.
 */
const FIRST_FOLLOW_UP_MS = 1000;
const LAST_FOLLOW_UP_MS = 4000;
const RECOMPUTE_FOLLOW_UPS_MS: readonly number[] = [FIRST_FOLLOW_UP_MS, LAST_FOLLOW_UP_MS];

/**
 * Refreshes one studio's client and VIP data now and after the background recompute. The later
 * refreshes are dropped when the component unmounts.
 */
function useRefreshAfterWrite(studioSlug: string): () => void {
  const queryClient = useQueryClient();
  const timers = useRef<ReturnType<typeof setTimeout>[]>([]);
  useEffect(
    () => () => {
      for (const timer of timers.current) {
        clearTimeout(timer);
      }
    },
    [],
  );
  return useCallback(() => {
    const refresh = (): void => {
      void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
      void queryClient.invalidateQueries({ queryKey: vipKey(studioSlug) });
    };
    refresh();
    timers.current.push(...RECOMPUTE_FOLLOW_UPS_MS.map((delay) => setTimeout(refresh, delay)));
  }, [queryClient, studioSlug]);
}

export type {
  ClientEvent,
  ClientEventInput,
  ClientEventKind,
  ClientScore,
  RankingView,
  ScoreComponents,
  VipDistribution,
  VipRanking,
  VipRankingEntry,
  VipTier,
  VipTierInput,
  VipTierList,
};
export {
  distributionQuery,
  EVENT_KINDS,
  eventsQuery,
  KIND_LABELS,
  MAX_TIERS,
  rankingQuery,
  recordEvent,
  saveTiers,
  scoreQuery,
  takesValue,
  tiersQuery,
  useRefreshAfterWrite,
  vipFailureMessage,
  vipKey,
  voidEvent,
};
