import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { CampaignCounts } from "./CampaignCounts.tsx";
import { CampaignFacts } from "./CampaignFacts.tsx";
import type { Campaign } from "./campaignQueries.ts";
import { campaignsQuery } from "./campaignQueries.ts";
import { LoadState } from "./LoadState.tsx";

const SKELETON_WIDTHS = ["w-48", "w-40", "w-56"] as const;

/** The name's link covers the whole row, so a tap anywhere opens the campaign. */
function CampaignRow({ campaign }: { campaign: Campaign }): ReactElement {
  const params = useMemo(() => ({ campaignId: campaign.id }), [campaign.id]);
  return (
    <li className="group relative flex min-h-14 flex-col gap-2 py-4 transition-colors duration-fast ease-out hover:bg-card">
      <Link
        to="/app/campaigns/$campaignId"
        params={params}
        className="self-start text-base font-semibold break-words text-foreground group-hover:text-primary-text after:absolute after:inset-0"
      >
        {campaign.name}
      </Link>
      <CampaignFacts campaign={campaign} className="text-sm" />
      {campaign.status === "sent" ? <CampaignCounts counts={campaign.counts} dense /> : undefined}
    </li>
  );
}

function SkeletonRows(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-border">
        {SKELETON_WIDTHS.map((width) => (
          <li key={width} className="flex min-h-14 flex-col justify-center gap-2 py-4">
            <span className={`h-4 rounded-sm bg-muted motion-safe:animate-pulse ${width}`} />
            <span className="h-3 w-32 rounded-sm bg-muted motion-safe:animate-pulse" />
          </li>
        ))}
      </ul>
    </div>
  );
}

/** The studio's campaigns, newest first: name, kind, channel, status and, once sent, the message counts. */
function CampaignList({ studioSlug }: { studioSlug: string }): ReactElement {
  const campaigns = useQuery(campaignsQuery(studioSlug));
  if (campaigns.isError) {
    return <LoadState isPending={false} error={campaigns.error} failed={m.campaigns_failed} />;
  }
  if (campaigns.isPending) {
    return <SkeletonRows />;
  }
  if (campaigns.data.length === 0) {
    return <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.campaigns_empty()}</p>;
  }
  return (
    <ul className="divide-y divide-border border-y border-border">
      {campaigns.data.map((campaign) => (
        <CampaignRow key={campaign.id} campaign={campaign} />
      ))}
    </ul>
  );
}

export { CampaignList };
