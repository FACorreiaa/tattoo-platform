import type { components } from "@tp/api-client";

import type { PublicStudio } from "@/features/studio/loadStudio.ts";
import { loadStudio } from "@/features/studio/loadStudio.ts";
import { apiClient } from "@/lib/api.ts";

type PublicPoll = components["schemas"]["PublicPoll"];
type PollVoteInput = components["schemas"]["PollVoteInput"];

/** The poll with its studio (for the name and the way to its page), that there is none, or no answer. */
type PollAnswer = { found: true; poll: PublicPoll; studio: PublicStudio } | { found: false } | { failed: true };
/** The vote was stored, or the API's error `code` (`failed` when there was no answer to read one from). */
type VoteAnswer = { ok: true } | { ok: false; code: string };

const NOT_FOUND = 404;

/**
 * `GET /public/studios/{slug}/polls/{pollId}`, and the studio at the same time: the poll's answer does
 * not carry the studio's name. A draft poll, another studio's poll and an unknown slug are all "not found".
 */
async function getPublicPoll(slug: string, pollId: string): Promise<PollAnswer> {
  try {
    const [studio, { data, response }] = await Promise.all([
      loadStudio(slug),
      apiClient.GET("/public/studios/{slug}/polls/{pollId}", { params: { path: { slug, pollId } } }),
    ]);
    if (!studio.found || response.status === NOT_FOUND) {
      return { found: false };
    }
    return data === undefined ? { failed: true } : { found: true, poll: data, studio: studio.studio };
  } catch {
    return { failed: true };
  }
}

/** `POST /public/studios/{slug}/polls/{pollId}/vote`. A repeat replaces the vote. */
async function votePublicPoll(slug: string, pollId: string, vote: PollVoteInput): Promise<VoteAnswer> {
  try {
    const { data, error } = await apiClient.POST("/public/studios/{slug}/polls/{pollId}/vote", {
      params: { path: { slug, pollId } },
      body: vote,
    });
    return data === undefined ? { ok: false, code: error?.code ?? "failed" } : { ok: true };
  } catch {
    return { ok: false, code: "failed" };
  }
}

export type { PollAnswer, PollVoteInput, PublicPoll, VoteAnswer };
export { getPublicPoll, votePublicPoll };
