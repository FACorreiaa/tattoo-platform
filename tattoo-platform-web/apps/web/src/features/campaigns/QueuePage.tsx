import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { CampaignGate } from "./CampaignGate.tsx";
import { WhatsAppQueue } from "./WhatsAppQueue.tsx";

interface QueueProps {
  studio: { slug: string; name: string };
  campaignId: string;
}

function Queue({ studio, campaignId }: QueueProps): ReactElement {
  useDocumentTitle(`${m.queue_title()} · ${studio.name}`);
  const params = useMemo(() => ({ campaignId }), [campaignId]);
  return (
    <section aria-labelledby="queue-title" className="flex flex-col gap-8">
      <Link
        to="/app/campaigns/$campaignId"
        params={params}
        className="inline-flex min-h-11 items-center self-start font-medium text-primary-text underline-offset-4 transition-colors duration-fast ease-out hover:underline"
      >
        {m.queue_back()}
      </Link>
      <div className="flex max-w-(--container-prose) flex-col gap-2">
        <h1 id="queue-title" className={CONSOLE_TITLE}>
          {m.queue_title()}
        </h1>
        <p className="text-base text-muted-foreground">{m.queue_lead()}</p>
      </div>
      <WhatsAppQueue studioSlug={studio.slug} campaignId={campaignId} />
    </section>
  );
}

/** `/app/campaigns/$campaignId/queue`, for staff: the WhatsApp messages to send by hand, one at a time. */
function QueuePage({ campaignId }: { campaignId: string }): ReactElement {
  const render = useCallback(
    (studio: { slug: string; name: string }) => <Queue studio={studio} campaignId={campaignId} />,
    [campaignId],
  );
  return <CampaignGate>{render}</CampaignGate>;
}

export { QueuePage };
