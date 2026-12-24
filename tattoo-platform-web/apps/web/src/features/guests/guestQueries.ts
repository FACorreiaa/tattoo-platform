import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import type { StatusState } from "@/ui/StatusBadge.tsx";

type GuestSpot = components["schemas"]["GuestSpot"];
type GuestSpotSummary = components["schemas"]["GuestSpotSummary"];
type InviteInput = components["schemas"]["InviteGuestRequest"];
type InviteResult = components["schemas"]["InviteGuestResponse"];
type StudioSettings = components["schemas"]["StudioSettings"];

/** The spots, as the owner reads them: happening now, upcoming, and over (ended or cancelled). */
interface SpotGroups {
  active: GuestSpot[];
  upcoming: GuestSpot[];
  past: GuestSpot[];
}

async function fetchSpots(): Promise<GuestSpot[]> {
  const { data, error, response } = await apiClient.GET("/guest-spots");
  if (data === undefined) {
    throw new ApiFailureError("GET /guest-spots", response, error);
  }
  return data.items;
}

async function fetchSettings(): Promise<StudioSettings> {
  const { data, error, response } = await apiClient.GET("/studio/settings");
  if (data === undefined) {
    throw new ApiFailureError("GET /studio/settings", response, error);
  }
  return data;
}

/** Every guest-spot key starts with these two, so a write refreshes one studio's spots at once. */
function spotsKey(studioSlug: string): readonly ["guest-spots", string] {
  return ["guest-spots", studioSlug];
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function spotsQuery(studioSlug: string) {
  return queryOptions({ queryKey: spotsKey(studioSlug), queryFn: fetchSpots, retry: retryOnlyFailures });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function settingsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["studio-settings", studioSlug],
    queryFn: fetchSettings,
    retry: retryOnlyFailures,
  });
}

async function inviteGuest(input: InviteInput): Promise<InviteResult> {
  const { data, error, response } = await apiClient.POST("/guest-spots", { body: input });
  if (data === undefined) {
    throw new ApiFailureError("POST /guest-spots", response, error);
  }
  return data;
}

async function cancelSpot(spotId: string): Promise<void> {
  const { error, response } = await apiClient.POST("/guest-spots/{spotId}/cancel", { params: { path: { spotId } } });
  if (!response.ok) {
    throw new ApiFailureError("cancelling a guest spot", response, error);
  }
}

async function acceptSpot(spotId: string): Promise<void> {
  const { error, response } = await apiClient.POST("/guest-spots/{spotId}/accept", { params: { path: { spotId } } });
  if (!response.ok) {
    throw new ApiFailureError("accepting a guest spot", response, error);
  }
}

async function saveSettings(settings: StudioSettings): Promise<StudioSettings> {
  const { data, error, response } = await apiClient.PATCH("/studio/settings", { body: settings });
  if (data === undefined) {
    throw new ApiFailureError("PATCH /studio/settings", response, error);
  }
  return data;
}

/** Groups by the API's own `access`; the window is never worked out here. The API's order is kept. */
function groupSpots(spots: readonly GuestSpot[]): SpotGroups {
  return {
    active: spots.filter(({ access }) => access === "active"),
    upcoming: spots.filter(({ access }) => access === "upcoming"),
    past: spots.filter(({ access }) => access === "ended" || access === "cancelled"),
  };
}

/** What a row says about a spot: its status while it is current or ahead, why it is over once it is past. */
function spotStatusLabel(spot: GuestSpot): string {
  if (spot.access === "ended") {
    return m.guest_status_ended();
  }
  const labels = {
    invited: () => m.guest_status_invited(),
    confirmed: () => m.guest_status_confirmed(),
    cancelled: () => m.guest_status_cancelled(),
  } as const;
  return labels[spot.status]();
}

/** How a spot's badge looks: an invited guest still has to answer; one that is over is plain. */
function spotStatusBadge(spot: GuestSpot): StatusState {
  if (spot.access === "ended" || spot.status === "cancelled") {
    return "plain";
  }
  return spot.status === "confirmed" ? "good" : "waiting";
}

/** The studio time zones a studio can pick, in this order, each named in the active language. */
const TIME_ZONES: readonly { value: string; label: () => string }[] = [
  { value: "Europe/Lisbon", label: () => m.tz_europe_lisbon() },
  { value: "Europe/Madrid", label: () => m.tz_europe_madrid() },
  { value: "Europe/London", label: () => m.tz_europe_london() },
  { value: "Atlantic/Azores", label: () => m.tz_atlantic_azores() },
  { value: "Atlantic/Madeira", label: () => m.tz_atlantic_madeira() },
];

/**
 * When a spot's access opens, as the day in the studio's `timeZone`. The API sends the instant,
 * 00:00 studio time, which in a zone to the west is still the day before.
 */
function formatOpensAt(instant: string, timeZone: string): string {
  return new Intl.DateTimeFormat(getLocale(), { day: "numeric", month: "long", timeZone }).format(new Date(instant));
}

/** What to say for each refusal a guest-spot operation can get. */
const REFUSALS: Readonly<Record<string, () => string>> = {
  guest_spot_inactive: () => m.guest_spot_inactive(),
  owner_only: () => m.owner_only(),
  guest_spot_not_found: () => m.guest_spot_not_found(),
  invalid_dates: () => m.invite_invalid_dates(),
  invalid_email: () => m.login_email_invalid(),
  invalid_guest_name: () => m.invite_invalid_name(),
  already_member: () => m.invite_already_member(),
  time_zone_in_use: () => m.window_error_time_zone_in_use(),
};

/** What to say for a refusal a guest-spot operation can get; `fallback` for the rest. */
function guestFailureMessage(error: unknown, fallback: () => string): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : REFUSALS[code];
  return (say ?? fallback)();
}

export type { GuestSpot, GuestSpotSummary, InviteInput, InviteResult, SpotGroups, StudioSettings };
export {
  acceptSpot,
  cancelSpot,
  formatOpensAt,
  groupSpots,
  guestFailureMessage,
  inviteGuest,
  saveSettings,
  settingsQuery,
  spotsKey,
  spotsQuery,
  spotStatusBadge,
  spotStatusLabel,
  TIME_ZONES,
};
