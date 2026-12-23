import type { QueryClient } from "@tanstack/react-query";
import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type Intake = components["schemas"]["Intake"];
type IntakeConversion = components["schemas"]["IntakeConversion"];
type IntakeCounts = components["schemas"]["IntakeCounts"];
type IntakeList = components["schemas"]["IntakeList"];
type IntakeStatus = components["schemas"]["IntakeStatus"];
type IntakeSummary = components["schemas"]["IntakeSummary"];
type MediaRef = components["schemas"]["MediaRef"];

/** How soon a card asks again while an image's variants are being made: they take a second or two. */
const PROCESSING_MS = 5000;

/** What to say for a refusal any of these operations can get; `fallback` for the rest. */
function intakeFailureMessage(error: unknown, fallback: () => string): string {
  switch (codeOf(error) ?? "") {
    case "forbidden_for_guest": {
      return m.forbidden_for_guest();
    }
    case "guest_spot_inactive": {
      return m.guest_spot_inactive();
    }
    default: {
      return fallback();
    }
  }
}

/** No such request in this studio; an address that is not an id gets `invalid_request`. */
function isIntakeGone(error: unknown): boolean {
  const code = codeOf(error);
  return code === "intake_not_found" || code === "invalid_request";
}

async function fetchIntakes(status: IntakeStatus, cursor = ""): Promise<IntakeList> {
  const query = cursor === "" ? { status } : { status, cursor };
  const { data, error, response } = await apiClient.GET("/intakes", { params: { query } });
  if (data === undefined) {
    throw new ApiFailureError("GET /intakes", response, error);
  }
  return data;
}

async function fetchIntake(intakeId: string): Promise<Intake> {
  const { data, error, response } = await apiClient.GET("/intakes/{intakeId}", { params: { path: { intakeId } } });
  if (data === undefined) {
    throw new ApiFailureError("GET /intakes/{intakeId}", response, error);
  }
  return data;
}

/** Moves a request to `status`: the request as it is now. 409 `invalid_transition` when it cannot go there. */
async function setIntakeStatus(intakeId: string, status: IntakeStatus): Promise<Intake> {
  const { data, error, response } = await apiClient.POST("/intakes/{intakeId}/status", {
    params: { path: { intakeId } },
    body: { status },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /intakes/{intakeId}/status", response, error);
  }
  return data;
}

/** The request's client: a new one, or (`created: false`) the one the studio had already. */
async function convertIntake(intakeId: string): Promise<IntakeConversion> {
  const { data, error, response } = await apiClient.POST("/intakes/{intakeId}/client", {
    params: { path: { intakeId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /intakes/{intakeId}/client", response, error);
  }
  return data;
}

/** Erases a request that has no client, with its images. One that is not there any more is as good as erased. */
async function deleteIntake(intakeId: string): Promise<void> {
  const { error, response } = await apiClient.DELETE("/intakes/{intakeId}", { params: { path: { intakeId } } });
  if (response.ok) {
    return;
  }
  const failure = new ApiFailureError("DELETE /intakes/{intakeId}", response, error);
  if (!isIntakeGone(failure)) {
    throw failure;
  }
}

/** Every list of the studio's requests starts with these: the badge's, the home's and the inbox's. */
function intakeListsKey(studioSlug: string): readonly ["intakes", string, "lists"] {
  return ["intakes", studioSlug, "lists"];
}

/** The first page of new requests, for the navigation's badge and the home: one request for both. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function newIntakesQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...intakeListsKey(studioSlug), "first-new"],
    queryFn: () => fetchIntakes("new"),
    retry: retryOnlyFailures,
  });
}

/** The inbox's pages for one status, newest first. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function intakePagesQuery(studioSlug: string, status: IntakeStatus) {
  return infiniteQueryOptions({
    queryKey: [...intakeListsKey(studioSlug), "pages", status],
    queryFn: ({ pageParam }) => fetchIntakes(status, pageParam),
    initialPageParam: "",
    getNextPageParam: (last) => last.nextCursor,
    retry: retryOnlyFailures,
  });
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function intakeQuery(studioSlug: string, intakeId: string) {
  return queryOptions({
    queryKey: ["intakes", studioSlug, "detail", intakeId],
    queryFn: () => fetchIntake(intakeId),
    retry: retryOnlyFailures,
    refetchInterval: ({ state }) => ((state.data?.referencesProcessing ?? 0) > 0 ? PROCESSING_MS : false),
  });
}

/** Asks for every list again, the ones not on screen too: going back must not show a request where it was. */
function refreshLists(queryClient: QueryClient, studioSlug: string): Promise<void> {
  return queryClient.invalidateQueries({ queryKey: intakeListsKey(studioSlug), refetchType: "all" });
}

export type { Intake, IntakeCounts, IntakeList, IntakeStatus, IntakeSummary, MediaRef };
export {
  convertIntake,
  deleteIntake,
  intakeFailureMessage,
  intakePagesQuery,
  intakeQuery,
  isIntakeGone,
  newIntakesQuery,
  refreshLists,
  setIntakeStatus,
};
