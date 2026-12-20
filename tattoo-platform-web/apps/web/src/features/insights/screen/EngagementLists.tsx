import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { EngagementList } from "./EngagementList.tsx";
import { FadingTable } from "./FadingTable.tsx";
import type { EngagementItem } from "./overviewQueries.ts";
import { RankingTable } from "./RankingTable.tsx";

function fadingTable(items: readonly EngagementItem[]): ReactElement {
  return <FadingTable items={items} />;
}

function rankingTable(items: readonly EngagementItem[]): ReactElement {
  return <RankingTable items={items} />;
}

/** "A perder atenção", then the most and the least engaged: three readings of `listEngagement`. */
function EngagementLists({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <>
      <EngagementList
        studioSlug={studioSlug}
        order="fading"
        id="insights-fading"
        title={m.insights_fading_title()}
        lead={m.insights_fading_lead()}
        empty={m.insights_fading_empty()}
      >
        {fadingTable}
      </EngagementList>
      <EngagementList
        studioSlug={studioSlug}
        order="most"
        id="insights-most"
        title={m.insights_most_title()}
        empty={m.insights_engagement_empty()}
      >
        {rankingTable}
      </EngagementList>
      <EngagementList
        studioSlug={studioSlug}
        order="least"
        id="insights-least"
        title={m.insights_least_title()}
        empty={m.insights_engagement_empty()}
      >
        {rankingTable}
      </EngagementList>
    </>
  );
}

export { EngagementLists };
