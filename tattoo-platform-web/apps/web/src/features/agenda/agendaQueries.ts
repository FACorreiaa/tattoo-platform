import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { failureMessage } from "@/features/clients/clientQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { dayInStudio, toInstant } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

type Agenda = components["schemas"]["Agenda"];
type AgendaArtist = components["schemas"]["AgendaArtist"];
type AgendaArtistInput = components["schemas"]["AgendaArtistInput"];
type AgendaSettings = components["schemas"]["AgendaSettings"];
type Appointment = components["schemas"]["Appointment"];
type BusyBlock = components["schemas"]["BusyBlock"];
type BusyBlockInput = components["schemas"]["BusyBlockInput"];

/** The longest range `GET /agenda` answers at once. */
const SIX_WEEKS_MS = 3_628_800_000;
/** Where the first window of time off starts: at the moment it is read, each time it is read. */
const FROM_NOW = 0;

/** What to say for the refusals only agenda operations get; the shared ones come from `failureMessage`. */
const AGENDA_REFUSALS: Readonly<Record<string, () => string>> = {
  owner_only: () => m.owner_only(),
  service_not_found: () => m.services_not_found(),
  artist_not_found: () => m.agenda_artist_not_found(),
  busy_block_not_found: () => m.agenda_time_off_not_found(),
  appointment_not_found: () => m.session_not_found(),
  intake_not_found: () => m.inbox_not_found(),
  too_early: () => m.session_too_early(),
  block_from_calendar: () => m.agenda_time_off_calendar(),
};

function agendaFailureMessage(error: unknown, fallback: () => string): string {
  const say = AGENDA_REFUSALS[codeOf(error) ?? ""];
  return say === undefined ? failureMessage(error, fallback) : say();
}

/** Every read of the agenda itself starts with these two, so a write refreshes one studio's agenda at once. */
function agendaKey(studioSlug: string): readonly ["agenda", string] {
  return ["agenda", studioSlug];
}

async function fetchArtists(): Promise<AgendaArtist[]> {
  const { data, error, response } = await apiClient.GET("/agenda/artists");
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/artists", response, error);
  }
  return data.items;
}

/**
 * The owners and artists with their week, for the settings to start from. Never from the cache: a save replaces the
 * whole week, so it must not send back what an earlier visit read. Never again while the page is open: what is
 * typed there is newer.
 */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function artistsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["agenda-artists", studioSlug],
    queryFn: fetchArtists,
    retry: retryOnlyFailures,
    gcTime: 0,
    staleTime: Infinity,
  });
}

/** Replaces an artist's public name, booking switch and whole week. */
async function saveArtist(userId: string, input: AgendaArtistInput): Promise<AgendaArtist> {
  const { data, error, response } = await apiClient.PUT("/agenda/artists/{userId}", {
    params: { path: { userId } },
    body: input,
  });
  if (data === undefined) {
    throw new ApiFailureError("PUT /agenda/artists/{userId}", response, error);
  }
  return data;
}

/** The agenda between two instants, at most 42 days apart; of one artist when `artistId` is given. */
async function fetchAgenda(query: { from: string; to: string; artistId?: string }): Promise<Agenda> {
  const { data, error, response } = await apiClient.GET("/agenda", { params: { query } });
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda", response, error);
  }
  return data;
}

/** The time off entered by hand, of every artist, in a window of whole days in the studio. */
interface TimeOffPage {
  timeZone: string;
  /** Midnight in the studio after the last day shown: where the next window starts. */
  until: number;
  blocks: BusyBlock[];
}

/** The window from `from`, or from now when it is `FROM_NOW`. */
async function fetchTimeOff(from: number): Promise<TimeOffPage> {
  const start = from === FROM_NOW ? Date.now() : from;
  const end = new Date(start + SIX_WEEKS_MS).toISOString();
  const { timeZone, busy } = await fetchAgenda({ from: new Date(start).toISOString(), to: end });
  // The day `end` falls on is only partly there, so it waits, whole, for the next window.
  const until = Date.parse(toInstant(dayInStudio(end, timeZone), "00:00", timeZone));
  const blocks = busy.filter(({ source, startsAt }) => source === "manual" && Date.parse(startsAt) < until);
  return { timeZone, until, blocks };
}

/** The time off from now on, a window at a time. There is always a next one: time off has no last day. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function timeOffPagesQuery(studioSlug: string) {
  return infiniteQueryOptions({
    queryKey: [...agendaKey(studioSlug), "time-off"],
    queryFn: ({ pageParam }) => fetchTimeOff(pageParam),
    initialPageParam: FROM_NOW,
    getNextPageParam: ({ until }) => until,
    retry: retryOnlyFailures,
  });
}

async function addTimeOff(input: BusyBlockInput): Promise<BusyBlock> {
  const { data, error, response } = await apiClient.POST("/agenda/busy-blocks", { body: input });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/busy-blocks", response, error);
  }
  return data;
}

async function removeTimeOff(blockId: string): Promise<void> {
  const { error, response } = await apiClient.DELETE("/agenda/busy-blocks/{blockId}", {
    params: { path: { blockId } },
  });
  if (!response.ok) {
    throw new ApiFailureError("DELETE /agenda/busy-blocks/{blockId}", response, error);
  }
}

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

async function saveAgendaSettings(input: AgendaSettings): Promise<AgendaSettings> {
  const { data, error, response } = await apiClient.PUT("/agenda/settings", { body: input });
  if (data === undefined) {
    throw new ApiFailureError("PUT /agenda/settings", response, error);
  }
  return data;
}

export type {
  Agenda,
  AgendaArtist,
  AgendaArtistInput,
  AgendaSettings,
  Appointment,
  BusyBlock,
  BusyBlockInput,
  TimeOffPage,
};
export {
  addTimeOff,
  agendaFailureMessage,
  agendaKey,
  agendaSettingsQuery,
  artistsQuery,
  fetchAgenda,
  removeTimeOff,
  saveAgendaSettings,
  saveArtist,
  timeOffPagesQuery,
};
