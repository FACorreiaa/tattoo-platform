import type { Appointment } from "./agendaQueries.ts";

/** What the API lets the studio do with a session as it stands. */
interface SessionActions {
  /** Another time, or none at all. */
  canChange: boolean;
  canComplete: boolean;
  canMiss: boolean;
  /** The outcomes above correct one that was given already. */
  isCorrection: boolean;
}

/** A called-off session, or a request that lapsed, only stays on record. */
function isClosed({ status }: Pick<Appointment, "status">): boolean {
  return status !== "requested" && status !== "confirmed" && status !== "completed" && status !== "no_show";
}

/** A booking request that is not a session: it waits for an answer, or ended without one. */
function isRequest({ status }: Pick<Appointment, "status">): boolean {
  return status === "requested" || status === "declined" || status === "expired";
}

function actionsOf({ status }: Pick<Appointment, "status">, hasStarted: boolean): SessionActions {
  const isWaiting = status === "confirmed" && hasStarted;
  return {
    canChange: status === "confirmed",
    canComplete: isWaiting || status === "no_show",
    canMiss: isWaiting || status === "completed",
    isCorrection: status === "completed" || status === "no_show",
  };
}

export type { SessionActions };
export { actionsOf, isClosed, isRequest };
