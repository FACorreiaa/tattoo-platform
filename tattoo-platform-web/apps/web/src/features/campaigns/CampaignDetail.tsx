import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { BackToCampaigns } from "./BackToCampaigns.tsx";
import { CampaignComposer } from "./CampaignComposer.tsx";
import type { Campaign } from "./campaignQueries.ts";
import { campaignQuery, useRefreshCampaigns } from "./campaignQueries.ts";
import { CampaignSummary } from "./CampaignSummary.tsx";
import { LoadState } from "./LoadState.tsx";

/** The composer's save sets the draft's own cache entry; there is nothing more to do here. */
function keepDraft(): void {
  // Intentionally empty.
}

interface CampaignDetailProps {
  studio: { slug: string; name: string };
  campaignId: string;
}

/**
 * A draft opens in the composer, with its preview; a sent campaign shows its summary. After a send the
 * counts are read again while the background sends them.
 */
function CampaignDetail({ studio, campaignId }: CampaignDetailProps): ReactElement {
  const queryClient = useQueryClient();
  const campaign = useQuery(campaignQuery(studio.slug, campaignId));
  const refresh = useRefreshCampaigns(studio.slug);
  useDocumentTitle(`${campaign.data?.name ?? m.campaigns_title()} · ${studio.name}`);
  const sent = useCallback(
    (stored: Campaign) => {
      queryClient.setQueryData(campaignQuery(studio.slug, stored.id).queryKey, stored);
      refresh();
    },
    [queryClient, refresh, studio.slug],
  );
  return (
    <article className="flex flex-col gap-8">
      <BackToCampaigns />
      <LoadState isPending={campaign.isPending} error={campaign.error} failed={m.campaign_failed} />
      {campaign.data?.status === "draft" ? (
        <>
          <h1 className={CONSOLE_TITLE}>{campaign.data.name}</h1>
          <CampaignComposer
            key={campaign.data.id}
            studioSlug={studio.slug}
            campaign={campaign.data}
            onSaved={keepDraft}
            onSent={sent}
          />
        </>
      ) : undefined}
      {campaign.data?.status === "sent" ? <CampaignSummary campaign={campaign.data} /> : undefined}
    </article>
  );
}

export type { CampaignDetailProps };
export { CampaignDetail };
