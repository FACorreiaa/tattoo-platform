import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { formatDay } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { CampaignCounts } from "./CampaignCounts.tsx";
import type { Campaign } from "./campaignQueries.ts";
import { CHANNEL_LABELS, KIND_LABELS } from "./campaignQueries.ts";

/**
 * A sent campaign: its name, kind, channel and day, and how many of its messages are queued, sent,
 * skipped and failed. A WhatsApp campaign's messages wait to be sent by hand, from "Abrir fila".
 */
function CampaignSummary({ campaign }: { campaign: Campaign }): ReactElement {
  const params = useMemo(() => ({ campaignId: campaign.id }), [campaign.id]);
  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-2">
        <h1 className={CONSOLE_TITLE}>{campaign.name}</h1>
        <p className="text-base text-muted-foreground">
          {m.campaign_row_meta({
            kind: KIND_LABELS[campaign.kind](),
            channel: CHANNEL_LABELS[campaign.channel](),
            status:
              campaign.sentAt === undefined
                ? m.campaign_status_draft()
                : m.campaign_status_sent_on({ date: formatDay(campaign.sentAt) }),
          })}
        </p>
      </div>
      <section aria-labelledby="campaign-counts" className="flex flex-col gap-4">
        <h2 id="campaign-counts" className="text-xl font-semibold">
          {m.campaign_counts_title()}
        </h2>
        <CampaignCounts counts={campaign.counts} />
      </section>
      {campaign.channel === "whatsapp" ? (
        <div className="flex flex-col items-start gap-3">
          <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.campaign_queue_lead()}</p>
          <Link to="/app/campaigns/$campaignId/queue" params={params} className={linkButtonStyles("primary")}>
            {m.campaign_open_queue()}
          </Link>
        </div>
      ) : undefined}
    </div>
  );
}

export { CampaignSummary };
