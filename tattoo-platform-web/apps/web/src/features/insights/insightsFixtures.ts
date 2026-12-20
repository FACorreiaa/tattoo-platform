import type { ClientInsights } from "./insightsQueries.ts";

/** A client nobody has seen on the studio's page: no score, no styles, never asked. */
const NO_INSIGHTS: ClientInsights = { score: 0, status: "never", consent: "unasked", styles: [], recent: [] };

export { NO_INSIGHTS };
