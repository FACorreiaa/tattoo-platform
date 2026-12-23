import { useSyncExternalStore } from "react";

import type { Appointment } from "./agendaQueries.ts";
import { watchClock } from "./clock.ts";

const MINUTE_MS = 60_000;

/**
 * The minutes the studio still has to answer a request, by this device's clock, 0 once there are none; undefined for
 * anything else.
 */
function useMinutesLeft({ status, expiresAt }: Pick<Appointment, "expiresAt" | "status">): number | undefined {
  const until = status === "requested" && expiresAt !== undefined ? Date.parse(expiresAt) : undefined;
  return useSyncExternalStore(watchClock, () =>
    until === undefined ? undefined : Math.max(0, Math.ceil((until - Date.now()) / MINUTE_MS)),
  );
}

export { useMinutesLeft };
