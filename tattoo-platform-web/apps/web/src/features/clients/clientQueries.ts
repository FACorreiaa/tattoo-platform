import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { formatSpotDates, roleLabel } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";

type Client = components["schemas"]["Client"];
type ClientDetail = components["schemas"]["ClientDetail"];
type ClientErased = components["schemas"]["ClientErased"];
type ClientInput = components["schemas"]["ClientInput"];
type ClientPage = components["schemas"]["ClientList"];
type ClientRef = components["schemas"]["ClientRef"];
type ClientSource = components["schemas"]["ClientSource"];
type StudioMember = components["schemas"]["StudioMember"];

/** What to say for each refusal any client operation can get. */
const REFUSALS: Readonly<Record<string, () => string>> = {
  guest_spot_inactive: () => m.guest_spot_inactive(),
  forbidden_for_guest: () => m.forbidden_for_guest(),
  client_not_found: () => m.client_not_found(),
  not_a_member: () => m.not_a_member(),
  owner_only: () => m.owner_only(),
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

/** Everything the studio holds about the client, as a zip. The owner's alone. */
async function exportClient(clientId: string): Promise<Blob> {
  const { data, error, response } = await apiClient.GET("/clients/{clientId}/export", {
    params: { path: { clientId } },
    parseAs: "blob",
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /clients/{clientId}/export", response, error);
  }
  return data;
}

/** Erases the client for good, and says how many of their sessions may stay in an artist's calendar. */
async function eraseClient(clientId: string): Promise<ClientErased> {
  const { data, error, response } = await apiClient.DELETE("/clients/{clientId}", { params: { path: { clientId } } });
  if (data === undefined) {
    throw new ApiFailureError("DELETE /clients/{clientId}", response, error);
  }
  return data;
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

/** A member's role, and for a guest the days of their spot. */
function describeMember(member: StudioMember): string {
  return member.spot === undefined
    ? roleLabel(member.role)
    : m.member_guest_spot({ dates: formatSpotDates(member.spot) });
}

// The console's shared helpers (src/lib), passed on so the client pages keep one import for their data.
export type { MemberRole, SpotDates } from "@/lib/members.ts";
export { formatSpotDates } from "@/lib/members.ts";
export { codeOf, isRefusal, isSessionLost, isStudioSwitch } from "@/lib/apiFailure.ts";
export type { Client, ClientDetail, ClientErased, ClientInput, ClientPage, ClientRef, ClientSource, StudioMember };
export {
  ApiFailureError,
  atHandle,
  clientQuery,
  clientsKey,
  clientsQuery,
  describeMember,
  eraseClient,
  exportClient,
  failureMessage,
  membersQuery,
  saveClient,
  setArtist,
  SOURCE_LABELS,
  SOURCES,
};
