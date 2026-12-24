import { NO_REQUESTS } from "./overviewFixtures.ts";
import type { InsightsRequests } from "./requestsQuery.ts";

const QUIET_SHOWN = 9;

/** Six requests since October, two of them still to answer. */
const SIX_REQUESTS: InsightsRequests = {
  months: [
    ...NO_REQUESTS.months.slice(0, QUIET_SHOWN),
    { month: "2026-10", received: 1, answered: 1, booked: 1 },
    { month: "2026-11", received: 0, answered: 0, booked: 0 },
    { month: "2026-12", received: 5, answered: 3, booked: 1 },
  ],
  sources: [
    { source: "instagram", received: 4, answered: 3, booked: 2 },
    { received: 2, answered: 1, booked: 0 },
  ],
  styles: [
    { styleId: "60000000-0000-4000-8000-000000000001", name: "Fine line", received: 5, answered: 3, booked: 2 },
    { received: 1, answered: 1, booked: 0 },
  ],
  zones: [
    { zone: "forearm", received: 1, answered: 1, booked: 1 },
    { zone: "ribs", received: 1, answered: 1, booked: 1 },
    { zone: "hand", received: 1, answered: 1, booked: 0 },
    { zone: "thigh", received: 1, answered: 1, booked: 0 },
    { zone: "calf", received: 1, answered: 0, booked: 0 },
    { zone: "hip", received: 1, answered: 0, booked: 0 },
  ],
  medianReplyMinutes: 300,
  replies: 4,
  waiting: 2,
};

export { SIX_REQUESTS };
