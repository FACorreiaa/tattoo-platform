import type { CalendarDate } from "@internationalized/date";
import { parseDate } from "@internationalized/date";
import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { failureMessage } from "@/features/clients/clientQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

type Poll = components["schemas"]["Poll"];
type PollInput = components["schemas"]["PollInput"];
type PollResults = components["schemas"]["PollResults"];
type PollVoter = components["schemas"]["PollVoter"];
type Client = components["schemas"]["Client"];

const MIN_OPTIONS = 2;
const MAX_OPTIONS = 6;
const QUESTION_MAX = 200;
const LABEL_MAX = 80;

/** An option as the editor holds it: a stable `key` for the row, and `styleId` empty for "no style". */
interface DraftOption {
  key: number;
  label: string;
  styleId: string;
}

interface Draft {
  question: string;
  options: readonly DraftOption[];
  /** The last day to vote, a day of the studio's; null is no day, so the poll stays open until it is closed. */
  closesOn: CalendarDate | null;
}

/** What is wrong with a draft, in words: the question, the number of options, each option by `key`, and the day. */
interface DraftErrors {
  closesOn?: string;
  question?: string;
  options?: string;
  labels?: Record<number, string>;
}

/** The length in characters (code points, as the API counts runes) of the text without its edges. */
function runes(text: string): number {
  return text.trim().match(/[\s\S]/gu)?.length ?? 0;
}

/**
 * The API's rules, checked here first: a question of 1 to 200 characters, 2 to 6 options of 1 to 80. Whether the
 * last day is over is the API's to say: it knows the studio's time zone.
 */
function validateDraft({ question, options }: Pick<Draft, "options" | "question">): DraftErrors {
  const errors: DraftErrors = {};
  if (runes(question) < 1 || runes(question) > QUESTION_MAX) {
    errors.question = m.poll_error_question();
  }
  if (options.length < MIN_OPTIONS || options.length > MAX_OPTIONS) {
    errors.options = m.poll_error_options_count();
  }
  const labels: Record<number, string> = {};
  for (const option of options) {
    if (runes(option.label) < 1 || runes(option.label) > LABEL_MAX) {
      labels[option.key] = m.poll_error_option_label();
    }
  }
  if (Object.keys(labels).length > 0) {
    errors.labels = labels;
  }
  return errors;
}

/** The request body. An update replaces the last day too: an absent one clears it. */
function toInput({ question, options, closesOn }: Draft): PollInput {
  return {
    question: question.trim(),
    options: options.map(({ label, styleId }) =>
      styleId === "" ? { label: label.trim() } : { label: label.trim(), styleId },
    ),
    ...(closesOn === null ? {} : { closesOn: closesOn.toString() }),
  };
}

/** The editor's starting point for a poll that is already saved. */
function draftOf(poll: Poll): Draft {
  return {
    question: poll.question,
    options: poll.options.map(({ label, styleId }, key) => ({ key, label, styleId: styleId ?? "" })),
    // oxlint-disable-next-line unicorn/no-null -- the date field's contract: null is "no day"
    closesOn: poll.closesOn === undefined ? null : parseDate(poll.closesOn),
  };
}

/** A last day to vote in words, such as "3 de janeiro de 2027". It is a calendar day, so it is read and shown in UTC. */
function formatClosesOn(day: string): string {
  const format = new Intl.DateTimeFormat(getLocale(), { dateStyle: "long", timeZone: "UTC" });
  return format.format(new Date(`${day}T00:00:00Z`));
}

/** The poll's public page, the address behind the story's link sticker. */
function pollUrl(origin: string, slug: string, pollId: string): string {
  return `${origin}/${slug}/poll/${pollId}`;
}

/** A voter can be made a client when they gave a handle and no client has it yet. */
function canAddAsClient(voter: PollVoter): boolean {
  return voter.clientId === undefined && voter.handle !== undefined && voter.handle !== "";
}

/** Only a draft can be edited; the API refuses any other. */
function isEditable(poll: Pick<Poll, "state">): boolean {
  return poll.state === "draft";
}

/** What to say for the refusals only poll operations get; the client refusals come from `failureMessage`. */
const POLL_REFUSALS: Readonly<Record<string, () => string>> = {
  invalid_poll_question: () => m.poll_error_question(),
  invalid_poll_options: () => m.poll_error_options_count(),
  invalid_poll_closes_on: () => m.poll_error_closes_on_range(),
  invalid_style: () => m.poll_error_style(),
  poll_not_draft: () => m.poll_error_not_draft(),
  invalid_poll_state: () => m.poll_error_state(),
  poll_not_found: () => m.poll_error_not_found(),
  voter_not_found: () => m.poll_error_voter_not_found(),
};

function pollFailureMessage(error: unknown, fallback: () => string): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : POLL_REFUSALS[code];
  return say === undefined ? failureMessage(error, fallback) : say();
}

function pollsKey(studioSlug: string): readonly ["polls", string] {
  return ["polls", studioSlug];
}

async function fetchPolls(): Promise<Poll[]> {
  const { data, error, response } = await apiClient.GET("/polls");
  if (data === undefined) {
    throw new ApiFailureError("GET /polls", response, error);
  }
  return data.items;
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function pollsQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...pollsKey(studioSlug), "list"],
    queryFn: fetchPolls,
    retry: retryOnlyFailures,
  });
}

async function fetchResults(pollId: string): Promise<PollResults> {
  const { data, error, response } = await apiClient.GET("/polls/{pollId}/results", {
    params: { path: { pollId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /polls/{pollId}/results", response, error);
  }
  return data;
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function resultsQuery(studioSlug: string, pollId: string) {
  return queryOptions({
    queryKey: [...pollsKey(studioSlug), "results", pollId],
    queryFn: () => fetchResults(pollId),
    retry: retryOnlyFailures,
  });
}

async function createPoll(input: PollInput): Promise<Poll> {
  const { data, error, response } = await apiClient.POST("/polls", { body: input });
  if (data === undefined) {
    throw new ApiFailureError("POST /polls", response, error);
  }
  return data;
}

async function updatePoll(pollId: string, input: PollInput): Promise<Poll> {
  const { data, error, response } = await apiClient.PUT("/polls/{pollId}", {
    params: { path: { pollId } },
    body: input,
  });
  if (data === undefined) {
    throw new ApiFailureError("PUT /polls/{pollId}", response, error);
  }
  return data;
}

async function openPoll(pollId: string): Promise<Poll> {
  const { data, error, response } = await apiClient.POST("/polls/{pollId}/open", { params: { path: { pollId } } });
  if (data === undefined) {
    throw new ApiFailureError("POST /polls/{pollId}/open", response, error);
  }
  return data;
}

async function closePoll(pollId: string): Promise<Poll> {
  const { data, error, response } = await apiClient.POST("/polls/{pollId}/close", { params: { path: { pollId } } });
  if (data === undefined) {
    throw new ApiFailureError("POST /polls/{pollId}/close", response, error);
  }
  return data;
}

/** The voter becomes a client (201), or the client the studio already had with this handle (200). */
async function addVoterAsClient(pollId: string, handle: string): Promise<Client> {
  const { data, error, response } = await apiClient.POST("/polls/{pollId}/voters/{handle}/client", {
    params: { path: { pollId, handle } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /polls/{pollId}/voters/{handle}/client", response, error);
  }
  return data;
}

export type { Draft, DraftErrors, DraftOption, Poll, PollInput, PollResults, PollVoter };
export {
  addVoterAsClient,
  canAddAsClient,
  closePoll,
  createPoll,
  draftOf,
  formatClosesOn,
  isEditable,
  LABEL_MAX,
  MAX_OPTIONS,
  MIN_OPTIONS,
  openPoll,
  pollFailureMessage,
  pollsKey,
  pollsQuery,
  pollUrl,
  QUESTION_MAX,
  resultsQuery,
  toInput,
  updatePoll,
  validateDraft,
};
