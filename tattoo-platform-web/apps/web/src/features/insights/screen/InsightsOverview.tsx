import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { InsightsContent } from "./InsightsContent.tsx";
import { overviewQuery } from "./overviewQueries.ts";
import { staleText } from "./staleText.ts";

function Loading(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <span aria-hidden="true" className="block aspect-video w-full rounded-sm bg-muted motion-safe:animate-pulse" />
    </div>
  );
}

interface OverviewProps {
  studioSlug: string;
  canOpenPosts: boolean;
}

/** The overview (`getInsightsOverview`), then everything drawn from it, or the empty state. */
function InsightsOverview({ studioSlug, canOpenPosts }: OverviewProps): ReactElement | undefined {
  const overview = useQuery(overviewQuery(studioSlug));
  useRecheckWhenLost(overview.error);
  if (overview.isPending) {
    return <Loading />;
  }
  if (overview.isError) {
    // A studio switched in another tab is said once, by the console's notice.
    return isStudioSwitch(overview.error) ? undefined : <ErrorNote>{m.insights_failed()}</ErrorNote>;
  }
  const stale = staleText(overview.data.computedAt);
  return (
    <>
      {stale === undefined ? undefined : <p className="text-sm text-subtle-foreground">{stale}</p>}
      <InsightsContent studioSlug={studioSlug} overview={overview.data} canOpenPosts={canOpenPosts} />
    </>
  );
}

export type { OverviewProps };
export { InsightsOverview };
