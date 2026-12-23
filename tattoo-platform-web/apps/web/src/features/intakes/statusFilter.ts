import { useSearch } from "@tanstack/react-router";

import { m } from "@/paraglide/messages.js";

import type { IntakeStatus } from "./intakeQueries.ts";

/** In the order a request goes through them. */
const STATUSES: readonly IntakeStatus[] = ["new", "replied", "booked", "archived"];

/** What the requests of a status are called together, on the filter. */
const FILTER_LABELS: Readonly<Record<IntakeStatus, () => string>> = {
  new: () => m.inbox_filter_new(),
  replied: () => m.inbox_filter_replied(),
  booked: () => m.inbox_filter_booked(),
  archived: () => m.inbox_filter_archived(),
};

/** What one request of a status is. */
const STATUS_LABELS: Readonly<Record<IntakeStatus, () => string>> = {
  new: () => m.inbox_status_new(),
  replied: () => m.inbox_status_replied(),
  booked: () => m.inbox_status_booked(),
  archived: () => m.inbox_status_archived(),
};

/** `?status=`, on the inbox and on the cards opened from it; left out for the new ones, the inbox's own start. */
interface StatusSearch {
  status?: IntakeStatus;
}

function statusOf(value: unknown): IntakeStatus | undefined {
  return STATUSES.find((status) => status === value);
}

function searchFor(status: IntakeStatus): StatusSearch {
  return status === "new" ? {} : { status };
}

/**
 * The filter in the address. Read here and not by the route's `validateSearch`: a route's options ship with every
 * public page. Anything that is not a status reads as "new".
 */
function useStatusFilter(): IntakeStatus {
  const search: Readonly<Record<string, unknown>> = useSearch({ strict: false });
  return statusOf(search["status"]) ?? "new";
}

export type { StatusSearch };
export { FILTER_LABELS, searchFor, STATUS_LABELS, STATUSES, statusOf, useStatusFilter };
