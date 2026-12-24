import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";

type PublicAppointment = components["schemas"]["PublicAppointment"];

const NOT_FOUND = 404;
const CONFLICT = 409;
const TOO_MANY = 429;
const GIVE_UP_MS = 60_000;

function inTime(): AbortSignal {
  return AbortSignal.timeout(GIVE_UP_MS);
}

type LinkAnswer = { kind: "open"; appointment: PublicAppointment } | { kind: "missing" } | { kind: "failed" };
/** `over`: it can no longer be cancelled. "failed" does not say that it was not. */
type CancelAnswer = LinkAnswer | { kind: "over" } | { kind: "tooMany" };

/** `GET /public/studios/{slug}/bookings/{token}`. It changes nothing, so a mail scanner can open the link. */
async function getAppointment(slug: string, token: string): Promise<LinkAnswer> {
  try {
    const { data, response } = await apiClient.GET("/public/studios/{slug}/bookings/{token}", {
      params: { path: { slug, token } },
      signal: inTime(),
    });
    if (data !== undefined) {
      return { kind: "open", appointment: data };
    }
    return { kind: response.status === NOT_FOUND ? "missing" : "failed" };
  } catch {
    return { kind: "failed" };
  }
}

const REFUSALS: Readonly<Record<number, "missing" | "over" | "tooMany">> = {
  [NOT_FOUND]: "missing",
  [CONFLICT]: "over",
  [TOO_MANY]: "tooMany",
};

/** `POST /public/studios/{slug}/bookings/{token}/cancel`. A second one answers as the first. */
async function cancelAppointment(slug: string, token: string): Promise<CancelAnswer> {
  try {
    const { data, response } = await apiClient.POST("/public/studios/{slug}/bookings/{token}/cancel", {
      params: { path: { slug, token } },
      signal: inTime(),
    });
    return data === undefined ? { kind: REFUSALS[response.status] ?? "failed" } : { kind: "open", appointment: data };
  } catch {
    return { kind: "failed" };
  }
}

/** The studio's name, for the way to its page; undefined when it could not be read, which only costs the name. */
async function getStudioName(slug: string): Promise<string | undefined> {
  try {
    const { data } = await apiClient.GET("/public/studios/{slug}", { params: { path: { slug } }, signal: inTime() });
    return data?.name;
  } catch {
    return undefined;
  }
}

export type { CancelAnswer, LinkAnswer, PublicAppointment };
export { cancelAppointment, getAppointment, getStudioName };
