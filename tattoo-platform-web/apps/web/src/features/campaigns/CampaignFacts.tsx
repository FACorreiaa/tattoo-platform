import type { ReactElement } from "react";

import { formatDay } from "@/features/vip/vipFormat.ts";
import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";

import type { Campaign } from "./campaignQueries.ts";
import { CHANNEL_LABELS, KIND_LABELS } from "./campaignQueries.ts";

/** A campaign's kind, its channel, and the day it was sent or that it is a draft, set apart by space. */
function CampaignFacts({ campaign, className }: { campaign: Campaign; className?: string }): ReactElement {
  return (
    <p className={cn("flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground", className)}>
      <span>{KIND_LABELS[campaign.kind]()}</span>
      <span>{CHANNEL_LABELS[campaign.channel]()}</span>
      <span>
        {campaign.sentAt === undefined
          ? m.campaign_status_draft()
          : m.campaign_status_sent_on({ date: formatDay(campaign.sentAt) })}
      </span>
    </p>
  );
}

export { CampaignFacts };
