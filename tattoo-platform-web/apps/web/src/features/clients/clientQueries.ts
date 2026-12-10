import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

type Client = components["schemas"]["Client"];
type ClientDetail = components["schemas"]["ClientDetail"];
type ClientInput = components["schemas"]["ClientInput"];
type ClientPage = components["schemas"]["ClientList"];
type ClientRef = components["schemas"]["ClientRef"];
type ClientSource = components["schemas"]["ClientSource"];
type StudioMember = components["schemas"]["StudioMember"];
type MemberRole = StudioMember["role"];
type SpotDates = components["schemas"]["SpotDates"];

const UNAUTHORIZED = 401;

/** A request the API refused: its status and the `code` of its error body, when it had one. */
class ApiFailureError extends Error {
  public override name = "ApiFailureError";
  public readonly status: number;
  public readonly code: string | undefined;
  /** The error body's message, such as `invalid field: phone`. Never shown; parsed only where the contract says so. */
  public readonly detail: string | undefined;

  public constructor(what: string, response: Response, error: unknown) {
    super(`${what} answered ${response.status}`);
    this.status = response.status;
    const body = typeof error === "object" && error !== null ? error : {};
    this.code = "code" in body && typeof body.code === "string" ? body.code : undefined;
    this.detail = "message" in body && typeof body.message === "string" ? body.message : undefined;
  }
}

/**
 * The session or its studio went away mid-visit: a 401, or a 403 `no_active_studio`. Only these mean
 * the console should recheck `/me`. A 403 `guest_spot_inactive` is an answer to show, not a reason to
 * recheck: `/me` would come back the same and the page would ask again.
 */
function isSessionLost(error: unknown): boolean {
  return error instanceof ApiFailureError && (error.status === UNAUTHORIZED || error.code === "no_active_studio");
}

function codeOf(error: unknown): string | undefined {
  return error instanceof ApiFailureError ? error.code : undefined;
}

/**
 * A write refused because the studio was switched in another tab (409 `studio_changed`). The console's
 * notice says so and `/me` is rechecked (`lib/api.ts`), so the page adds no message of its own.
 */
function isStudioSwitch(error: unknown): boolean {
  return codeOf(error) === "studio_changed";
}

/** What to say for each refusal any client operation can get. */
const REFUSALS: Readonly<Record<string, () => string>> = {
  guest_spot_inactive: () => m.guest_spot_inactive(),
  forbidden_for_guest: () => m.forbidden_for_guest(),
  client_not_found: () => m.client_not_found(),
  not_a_member: () => m.not_a_member(),
};

/** What to say for a refusal any client operation can get; `fallback` for the rest. */
function failureMessage(error: unknown, fallback: () => string): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : REFUSALS[code];
  return (say ?? fallback)();
}

async function fetchClients(search: string): Promise<ClientPage> {
  // oxlint-disable-next-line eslint/id-length -- `q` is the API's own parameter name
  const query = search.trim() === "" ? {} : { q: search };
  const { data, error, response } = await apiClient.GET("/clients", { params: { query } });
  if (data === undefined) {
    throw new ApiFailureError("GET /clients", response, error);
  }
  return data;
}

async function fetchClient(clientId: string): Promise<ClientDetail> {
  const { data, error, response } = await apiClient.GET("/clients/{clientId}", {
    params: { path: { clientId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /clients/{clientId}", response, error);
  }
  return data;
}

async function fetchMembers(): Promise<StudioMember[]> {
  const { data, error, response } = await apiClient.GET("/studio/members");
  if (data === undefined) {
    throw new ApiFailureError("GET /studio/members", response, error);
  }
  return data.items;
}

const SERVER_ERROR = 500;

/** The API answered with a 4xx: asking again gets the same answer, so there is no "try again". */
function isRefusal(error: unknown): boolean {
  return error instanceof ApiFailureError && error.status < SERVER_ERROR;
}

/** Retry a server error or a dropped connection once; never a refusal, so a guest-spot 403 cannot loop. */
function retryOnlyFailures(count: number, error: unknown): boolean {
  return count < 1 && !isRefusal(error);
}

/** Every key below starts with these two, so a write invalidates one studio's client data at once. */
function clientsKey(studioSlug: string): readonly ["clients", string] {
  return ["clients", studioSlug];
}

/** The clients matching `search` (all of them when blank). The list and the "referred by" picker share it. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function clientsQuery(studioSlug: string, search: string) {
  return queryOptions({
    queryKey: [...clientsKey(studioSlug), "list", search.trim()],
    queryFn: () => fetchClients(search),
    retry: retryOnlyFailures,
  });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function clientQuery(studioSlug: string, clientId: string) {
  return queryOptions({
    queryKey: [...clientsKey(studioSlug), "detail", clientId],
    queryFn: () => fetchClient(clientId),
    retry: retryOnlyFailures,
  });
}

/** The studio's members, for assigning artists. Staff only: never ask as a guest. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function membersQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["members", studioSlug],
    queryFn: fetchMembers,
    retry: retryOnlyFailures,
  });
}

/** Creates the client, or edits it when `clientId` is given (a full replace). */
async function saveClient(input: ClientInput, clientId?: string): Promise<Client> {
  const answer =
    clientId === undefined
      ? await apiClient.POST("/clients", { body: input })
      : await apiClient.PUT("/clients/{clientId}", { params: { path: { clientId } }, body: input });
  if (answer.data === undefined) {
    throw new ApiFailureError("saving a client", answer.response, answer.error);
  }
  return answer.data;
}

async function setArtist(clientId: string, userId: string, assigned: boolean): Promise<void> {
  const params = { params: { path: { clientId, userId } } };
  const answer = assigned
    ? await apiClient.PUT("/clients/{clientId}/artists/{userId}", params)
    : await apiClient.DELETE("/clients/{clientId}/artists/{userId}", params);
  if (!answer.response.ok) {
    throw new ApiFailureError("changing a client's artists", answer.response, answer.error);
  }
}

/** Instagram handles are stored without the @ and always shown with it. */
function atHandle(handle: string): string {
  return `@${handle}`;
}

const SOURCES: readonly ClientSource[] = ["instagram", "referral", "walk_in", "website", "event", "other"];

const SOURCE_LABELS: Readonly<Record<ClientSource, () => string>> = {
  instagram: () => m.client_source_instagram(),
  referral: () => m.client_source_referral(),
  walk_in: () => m.client_source_walk_in(),
  website: () => m.client_source_website(),
  event: () => m.client_source_event(),
  other: () => m.client_source_other(),
};

const ROLE_LABELS: Readonly<Record<MemberRole, () => string>> = {
  owner: () => m.member_role_owner(),
  artist: () => m.member_role_artist(),
  assistant: () => m.member_role_assistant(),
  guest: () => m.member_role_guest(),
};

/** A guest spot's days, such as "12–20 de janeiro". They are calendar days, so they are read and shown in UTC. */
function formatSpotDates(spot: SpotDates): string {
  const format = new Intl.DateTimeFormat(getLocale(), { day: "numeric", month: "long", timeZone: "UTC" });
  return format.formatRange(new Date(`${spot.startsOn}T00:00:00Z`), new Date(`${spot.endsOn}T00:00:00Z`));
}

/** A member's role, and for a guest the days of their spot. */
function describeMember(member: StudioMember): string {
  return member.spot === undefined
    ? ROLE_LABELS[member.role]()
    : m.member_guest_spot({ dates: formatSpotDates(member.spot) });
}

export type {
  Client,
  ClientDetail,
  ClientInput,
  ClientPage,
  ClientRef,
  ClientSource,
  MemberRole,
  SpotDates,
  StudioMember,
};
export {
  ApiFailureError,
  atHandle,
  clientQuery,
  clientsKey,
  clientsQuery,
  describeMember,
  failureMessage,
  formatSpotDates,
  isRefusal,
  isSessionLost,
  isStudioSwitch,
  membersQuery,
  saveClient,
  setArtist,
  SOURCE_LABELS,
  SOURCES,
};
