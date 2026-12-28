import type { components } from "@tp/api-client";

import type { Visitor } from "@/features/visitor/getVisitor.ts";
import { getVisitor } from "@/features/visitor/getVisitor.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError } from "@/lib/apiFailure.ts";

import type { PublicIntake } from "./decline.ts";

type SubmitIntake = components["schemas"]["SubmitIntake"];

/** What the form needs to open: the studio's rules and who is asking; that there is no studio; or no answer. */
type IntakeAnswer = { found: true; intake: PublicIntake; visitor: Visitor } | { found: false } | { failed: true };
type IntakeSessionStart = components["schemas"]["IntakeSession"];
/**
 * The studio has the lead, or the API's error `code`; "failed" says nothing about whether it was stored.
 * `unanswered` is a submit the API said nothing about: no answer at all, or a server error that is a proxy's
 * and not the API's own, which has a code.
 */
type SubmitAnswer = { ok: true; replyDays: number | undefined } | { ok: false; code: string; unanswered: boolean };

const NOT_FOUND = 404;
const SERVER_ERROR = 500;
/** The code of an answer that is not the API's own word, and of none at all. */
const FAILED = "failed";
const TOKEN_HEADER = "X-Tp-Intake";
const GIVE_UP_MS = 60_000;

/** Gives up on what holds the form: the browser alone may wait for minutes, or for good. */
function inTime(): AbortSignal {
  return AbortSignal.timeout(GIVE_UP_MS);
}

/** The headers of a request about the draft: its session's token. */
function withToken(token: string): Record<typeof TOKEN_HEADER, string> {
  return { [TOKEN_HEADER]: token };
}

/** `GET /public/studios/{slug}/intake`, and who the visitor is, at the same time. */
async function getIntake(slug: string): Promise<IntakeAnswer> {
  const signal = inTime();
  try {
    const [{ data, response }, visitor] = await Promise.all([
      apiClient.GET("/public/studios/{slug}/intake", { params: { path: { slug } }, signal }),
      getVisitor(slug, signal),
    ]);
    if (response.status === NOT_FOUND) {
      return { found: false };
    }
    if (data === undefined) {
      return { failed: true };
    }
    // A page newer than the API it talks to, during a rollout, gets an answer with no guests, whatever the type says.
    const sent: Partial<PublicIntake> = data;
    return { found: true, intake: { ...data, guests: sent.guests ?? [] }, visitor };
  } catch {
    return { failed: true };
  }
}

/** `POST /public/studios/{slug}/intake/sessions`: a new session's token and end. A refusal throws. */
async function startSession(slug: string): Promise<IntakeSessionStart> {
  const { data, error, response } = await apiClient.POST("/public/studios/{slug}/intake/sessions", {
    params: { path: { slug } },
    signal: inTime(),
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /intake/sessions", response, error);
  }
  return data;
}

/** `POST /public/studios/{slug}/intakes`. Never sent twice by itself: the hour's attempts are limited. */
async function submitIntake(slug: string, token: string, body: SubmitIntake): Promise<SubmitAnswer> {
  try {
    const { data, error, response } = await apiClient.POST("/public/studios/{slug}/intakes", {
      params: { path: { slug }, header: withToken(token) },
      body,
      signal: inTime(),
    });
    if (data !== undefined) {
      return { ok: true, replyDays: data.replyDays };
    }
    if (response.status >= SERVER_ERROR) {
      return { ok: false, code: FAILED, unanswered: error?.code === undefined };
    }
    return { ok: false, code: error?.code ?? FAILED, unanswered: false };
  } catch {
    return { ok: false, code: FAILED, unanswered: true };
  }
}

export type { IntakeAnswer, SubmitAnswer, SubmitIntake };
export { FAILED, getIntake, startSession, submitIntake, withToken };
