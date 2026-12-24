// `computedAt` and `lastAt` are `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import type { EngagementItem, InsightsMonth, InsightsOverview } from "./overviewQueries.ts";
import type { InsightsRequests } from "./requestsQuery.ts";

const MONTHS_SHOWN = 12;
const FIRST_MONTH_OF_2026 = 1;
const BUSY_MONTHS_SHOWN = 3;

/** `2026-01` … `2026-12`, every count zero: what the API answers for a studio nobody has visited. */
const QUIET_MONTHS: InsightsMonth[] = Array.from({ length: MONTHS_SHOWN }, (_unused, index) => ({
  month: `2026-${String(index + FIRST_MONTH_OF_2026).padStart(2, "0")}`,
  new: 0,
  active: 0,
  fading: 0,
  lost: 0,
}));

/** The same year with clients in the last three months: 6 counts above zero in all. */
const BUSY_MONTHS: InsightsMonth[] = [
  ...QUIET_MONTHS.slice(0, MONTHS_SHOWN - BUSY_MONTHS_SHOWN),
  { month: "2026-10", new: 2, active: 0, fading: 0, lost: 0 },
  { month: "2026-11", new: 1, active: 2, fading: 0, lost: 0 },
  { month: "2026-12", new: 0, active: 12, fading: 3, lost: 1 },
];

const FINE_LINE = "60000000-0000-4000-8000-000000000001";
const LINKED_POST = "70000000-0000-4000-8000-000000000001";
const GONE_POST = "70000000-0000-4000-8000-000000000002";
const COMPUTED_AT = "2026-12-19T03:00:00Z";

/** A studio with signals: months, two styles, a post the console still has and one it does not (`GONE_POST`). */
const BUSY: InsightsOverview = {
  computedAt: COMPUTED_AT,
  months: BUSY_MONTHS,
  topStyles: [
    { styleId: FINE_LINE, name: "Fine line", clients: 4, attributedViews: 9, anonymousViews: 31 },
    {
      styleId: "60000000-0000-4000-8000-000000000002",
      name: "Blackwork",
      clients: 1,
      attributedViews: 2,
      anonymousViews: 0,
    },
  ],
  topPosts: [
    { postId: LINKED_POST, title: "Rosa no antebraço", clients: 3, attributedViews: 5, anonymousViews: 12 },
    { postId: GONE_POST, title: "Cobra antiga", clients: 1, attributedViews: 1, anonymousViews: 2 },
  ],
};

/** A studio nobody has visited: twelve zero months, nothing viewed, the job never ran. */
const QUIET: InsightsOverview = { computedAt: null, months: QUIET_MONTHS, topStyles: [], topPosts: [] };

/** What `getInsightsRequests` answers for a studio nobody has asked. */
const NO_REQUESTS: InsightsRequests = {
  months: QUIET_MONTHS.map(({ month }) => ({ month, received: 0, answered: 0, booked: 0 })),
  sources: [],
  styles: [],
  zones: [],
  replies: 0,
  waiting: 0,
};

/** When Ana, the fading client, was last seen. */
const ANA_LAST_AT = "2026-10-01T10:00:00Z";
const ANA: EngagementItem = {
  clientId: "00000000-0000-4000-8000-000000000001",
  name: "Ana Fading",
  score: 12,
  status: "fading",
  lastAt: ANA_LAST_AT,
  tier: "Gold",
};
const BRUNO: EngagementItem = {
  clientId: "00000000-0000-4000-8000-000000000002",
  name: "Bruno Ativo",
  score: 80,
  status: "active",
  lastAt: "2026-12-18T10:00:00Z",
};
const CARLA: EngagementItem = {
  clientId: "00000000-0000-4000-8000-000000000003",
  name: "Carla Perdida",
  score: 1,
  status: "lost",
  lastAt: null,
  tier: null,
};

/** What `listEngagement` answers for each `order`. */
const ENGAGEMENT_BY_ORDER: Readonly<Record<string, EngagementItem[]>> = {
  fading: [ANA],
  most: [BRUNO, ANA],
  least: [CARLA],
};

export {
  ANA,
  ANA_LAST_AT,
  BRUNO,
  BUSY,
  BUSY_MONTHS,
  CARLA,
  COMPUTED_AT,
  ENGAGEMENT_BY_ORDER,
  LINKED_POST,
  NO_REQUESTS,
  QUIET,
  QUIET_MONTHS,
};
