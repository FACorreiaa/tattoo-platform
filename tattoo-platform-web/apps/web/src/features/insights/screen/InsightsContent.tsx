import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import { EngagementLists } from "./EngagementLists.tsx";
import { MonthNumbers } from "./MonthNumbers.tsx";
import type { InsightsOverview } from "./overviewQueries.ts";
import { StatusChart } from "./StatusChart.tsx";
import { hasActivity, monthRows } from "./statusChartData.ts";
import { TopPosts, TopStyles } from "./TopViews.tsx";

const SECTION_TITLE = "text-xl font-semibold";

/**
 * A studio nobody has visited yet: what insights come from (personal links) and where to start (a
 * client's page, which has the link to copy).
 */
function Empty(): ReactElement {
  return (
    <section aria-labelledby="insights-empty" className="flex max-w-(--container-prose) flex-col items-start gap-4">
      <h2 id="insights-empty" className={SECTION_TITLE}>
        {m.insights_empty_title()}
      </h2>
      <p className="text-base text-muted-foreground">{m.insights_empty_body()}</p>
      <Link to="/app/clients" className={linkButtonStyles("primary")}>
        {m.insights_empty_action()}
      </Link>
    </section>
  );
}

interface ContentProps {
  studioSlug: string;
  overview: InsightsOverview;
  /** Whether the console has a portfolio to link a post to (`Me.uploadsAvailable`). */
  canOpenPosts: boolean;
}

function Sections({ studioSlug, overview, canOpenPosts }: ContentProps): ReactElement {
  const rows = useMemo(() => monthRows(overview.months), [overview.months]);
  return (
    <>
      <section aria-labelledby="insights-chart" className="flex flex-col gap-4">
        <div className="flex max-w-(--container-prose) flex-col gap-2">
          <h2 id="insights-chart" className={SECTION_TITLE}>
            {m.insights_chart_title()}
          </h2>
          <p className="text-base text-muted-foreground">{m.insights_chart_lead()}</p>
        </div>
        <StatusChart rows={rows} />
        <MonthNumbers rows={rows} />
      </section>
      <EngagementLists studioSlug={studioSlug} />
      <TopStyles styles={overview.topStyles} />
      <TopPosts studioSlug={studioSlug} posts={overview.topPosts} canOpen={canOpenPosts} />
    </>
  );
}

/** Everything drawn from the overview, or the empty state for a studio with nothing to show yet. */
function InsightsContent({ studioSlug, overview, canOpenPosts }: ContentProps): ReactElement {
  return hasActivity(overview) ? (
    <Sections studioSlug={studioSlug} overview={overview} canOpenPosts={canOpenPosts} />
  ) : (
    <Empty />
  );
}

export type { ContentProps };
export { InsightsContent };
