import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { formatDay } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { CampaignCounts } from "./CampaignCounts.tsx";
import type { Campaign } from "./campaignQueries.ts";
import { campaignsQuery, CHANNEL_LABELS, KIND_LABELS } from "./campaignQueries.ts";
import { LoadState } from "./LoadState.tsx";

const SKELETON_WIDTHS = ["w-48", "w-40", "w-56"] as const;

function statusText(campaign: Campaign): string {
  return campaign.sentAt === undefined
    ? m.campaign_status_draft()
    : m.campaign_status_sent_on({ date: formatDay(campaign.sentAt) });
}

function CampaignRow({ campaign }: { campaign: Campaign }): ReactElement {
  const params = useMemo(() => ({ campaignId: campaign.id }), [campaign.id]);
  return (
    <li className="flex min-h-14 flex-col gap-2 py-4">
      <Link
        to="/app/campaigns/$campaignId"
        params={params}
        className="self-start text-base font-semibold break-words text-foreground hover:text-primary-text"
      >
        {campaign.name}
      </Link>
      <p className="text-sm text-muted-foreground">
        {m.campaign_row_meta({
          kind: KIND_LABELS[campaign.kind](),
          channel: CHANNEL_LABELS[campaign.channel](),
          status: statusText(campaign),
        })}
      </p>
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
