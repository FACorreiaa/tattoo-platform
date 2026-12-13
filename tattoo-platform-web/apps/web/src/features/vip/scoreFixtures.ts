// `null` is the API's own "never" and "none" in a score.
/* oxlint-disable unicorn/no-null */
import type { ClientScore } from "./vipQueries.ts";

/** A client the recompute has not reached yet: zero components, no tier, never computed. */
const UNSCORED: ClientScore = {
  components: {
    sessions: 0,
    spendPoints: 0,
    bookingsKept: 0,
    shopPurchases: 0,
    referralsConverted: 0,
    replies: 0,
    raw: 0,
    recency: 0,
    lastActivity: null,
    score: 0,
  },
  tier: null,
  computedAt: null,
};

/** A ledger with nothing in it. */
const NO_EVENTS = { items: [], total: 0 };

export { NO_EVENTS, UNSCORED };
