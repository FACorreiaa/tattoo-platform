import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";

type UnsubscribeState = components["schemas"]["UnsubscribeState"];

/** What the link said: its studio and channel, that it names no one, or that it could not be reached. */
type LinkAnswer = { found: true; state: UnsubscribeState } | { found: false } | { failed: true };

const NOT_FOUND = 404;

function answerOf(data: UnsubscribeState | undefined, response: Response): LinkAnswer {
  if (data !== undefined) {
    return { found: true, state: data };
  }
  return response.status === NOT_FOUND ? { found: false } : { failed: true };
}

/** `GET /public/unsubscribe/{token}`: read-only, so a mail scanner that opens the link changes nothing. */
async function readLink(token: string): Promise<LinkAnswer> {
  try {
    const { data, response } = await apiClient.GET("/public/unsubscribe/{token}", { params: { path: { token } } });
    return answerOf(data, response);
  } catch {
    return { failed: true };
  }
}

/** `POST /public/unsubscribe/{token}`: records the withdrawal; repeating it writes nothing more. */
async function unsubscribe(token: string): Promise<LinkAnswer> {
  try {
    const { data, response } = await apiClient.POST("/public/unsubscribe/{token}", { params: { path: { token } } });
    return answerOf(data, response);
  } catch {
    return { failed: true };
  }
}

export type { LinkAnswer, UnsubscribeState };
export { readLink, unsubscribe };
