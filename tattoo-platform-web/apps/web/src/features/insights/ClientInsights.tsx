import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { formatAgo, formatNumber, plural } from "@/features/vip/vipFormat.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { StatusBadge } from "@/ui/StatusBadge.tsx";

import type { ClientInsights as Insights, ClientStyleViews } from "./insightsQueries.ts";
import {
  clientInsightsQuery,
  ENGAGEMENT_BADGES,
  ENGAGEMENT_LABELS,
  INSIGHTS_CONSENT_LABELS,
} from "./insightsQueries.ts";
import { PersonalLink } from "./PersonalLink.tsx";

const SECTION_TITLE = "text-xl font-semibold";

/** "3 dias": the days on which the client viewed the style, counted in the active locale. */
function daysText(views: number): string {
  const count = formatNumber(views);
  return plural(
    views,
    () => m.client_styles_days_one({ count }),
    () => m.client_styles_days_other({ count }),
  );
}

/** The styles the client views, most viewed first as the API orders them. */
function StyleInterest({ styles }: { styles: ClientStyleViews[] }): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <h3 id="client-styles" className="text-base font-semibold">
        {m.client_styles_title()}
      </h3>
      {styles.length === 0 ? (
        <p className="text-base text-muted-foreground">{m.client_styles_empty()}</p>
      ) : (
        <ul aria-labelledby="client-styles" className="flex flex-col">
          {styles.map((style) => (
            <li key={style.styleId} className="flex min-h-11 items-center justify-between gap-4 border-b border-border">
              <span className="text-base break-words">{style.name}</span>
              <span className="shrink-0 text-sm text-muted-foreground tabular-nums">{daysText(style.views)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** Where the client stands (a badge with words), when they were last seen, and whether they share. */
function Engagement({ insights }: { insights: Insights }): ReactElement {
  const { lastAt } = insights;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-3">
        <StatusBadge state={ENGAGEMENT_BADGES[insights.status]}>{ENGAGEMENT_LABELS[insights.status]()}</StatusBadge>
        {typeof lastAt === "string" ? (
          <span className="text-sm text-muted-foreground">{m.client_insights_last({ when: formatAgo(lastAt) })}</span>
        ) : undefined}
      </div>
      <p className="text-base text-muted-foreground">{INSIGHTS_CONSENT_LABELS[insights.consent]()}</p>
    </div>
  );
}

function Loading(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <span aria-hidden="true" className="block h-24 w-full rounded-sm bg-muted motion-safe:animate-pulse" />
    </div>
  );
}

interface ClientInsightsProps {
  studioSlug: string;
  clientId: string;
}

/**
 * On the client page, for staff: the engagement badge and the styles the client views on the studio's
 * page (`getClientInsights`), then their personal link. The badge is worked out nightly, so a first visit
 * shows in the styles before it shows there. A guest gets none of this: do not render it for one.
 */
function ClientInsights({ studioSlug, clientId }: ClientInsightsProps): ReactElement {
  const insights = useQuery(clientInsightsQuery(studioSlug, clientId));
  return (
    <>
      <section aria-labelledby="client-insights" className="flex max-w-(--container-prose) flex-col gap-4">
        <h2 id="client-insights" className={SECTION_TITLE}>
          {m.client_insights_title()}
        </h2>
        {insights.isPending ? <Loading /> : undefined}
        {/* A studio switched in another tab is said once, by the console's notice. */}
        {insights.isError && !isStudioSwitch(insights.error) ? (
          <ErrorNote>{m.client_insights_failed()}</ErrorNote>
        ) : undefined}
        {insights.isSuccess ? (
          <>
            <Engagement insights={insights.data} />
            <StyleInterest styles={insights.data.styles} />
          </>
        ) : undefined}
      </section>
      <PersonalLink clientId={clientId} />
    </>
  );
}

export type { ClientInsightsProps };
export { ClientInsights };
