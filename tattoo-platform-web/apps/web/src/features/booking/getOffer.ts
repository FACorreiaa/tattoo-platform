import { apiClient } from "@/lib/api.ts";

import type { PublicBooking } from "./bookingApi.ts";

/** The browser alone may wait for minutes. */
const GIVE_UP_MS = 60_000;

/** `GET /public/studios/{slug}/booking`: undefined when it could not be read. */
async function getOffer(slug: string): Promise<PublicBooking | undefined> {
  try {
    const { data } = await apiClient.GET("/public/studios/{slug}/booking", {
      params: { path: { slug } },
      signal: AbortSignal.timeout(GIVE_UP_MS),
    });
    return data;
  } catch {
    return undefined;
  }
}

export { getOffer };
