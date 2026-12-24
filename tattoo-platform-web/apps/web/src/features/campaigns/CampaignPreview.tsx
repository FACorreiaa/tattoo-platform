import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { formatNumber, plural } from "@/features/vip/vipFormat.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { Campaign, CampaignPreview as Preview } from "./campaignQueries.ts";
import { campaignFailureMessage, previewQuery } from "./campaignQueries.ts";
import { SendDialog } from "./SendDialog.tsx";

/** The DESIGN.md warning mark: a 1.5 px outline triangle with an exclamation, in `currentColor`. */
function WarningIcon(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="M10 3.25 2.75 16.25h14.5L10 3.25ZM10 8.5v3.5M10 14.25h.01" />
    </svg>
  );
}

function Counts({ preview }: { preview: Preview }): ReactElement {
  const eligible = formatNumber(preview.eligible);
  return (
    <div className="flex flex-col gap-3">
      <p className="text-lg">
        {plural(
          preview.eligible,
          () => m.campaign_preview_eligible_one({ count: eligible }),
          () => m.campaign_preview_eligible_other({ count: eligible }),
        )}
      </p>
      <dl className="flex flex-col gap-1 text-sm text-muted-foreground">
        <div className="flex gap-2">
          <dt>{m.campaign_preview_no_consent()}</dt>
          <dd className="tabular-nums">{formatNumber(preview.excluded.noConsent)}</dd>
        </div>
        {preview.excluded.noContact > 0 ? (
          <div className="flex gap-2">
            <dt>{m.campaign_preview_no_contact()}</dt>
            <dd className="tabular-nums">{formatNumber(preview.excluded.noContact)}</dd>
          </div>
        ) : undefined}
      </dl>
      {preview.missingTierIds.length > 0 ? (
        <p className="flex items-start gap-2 text-sm text-warning">
          <WarningIcon />
          <span>{m.campaign_preview_missing_tiers()}</span>
        </p>
      ) : undefined}
    </div>
  );
}

function Sample({ sample }: { sample: NonNullable<Preview["sample"]> }): ReactElement {
  return (
    <div className="flex flex-col gap-2 rounded-md bg-card p-4">
      <h3 className="text-base font-semibold">{m.campaign_preview_sample({ name: sample.clientName })}</h3>
      {sample.subject === undefined ? undefined : (
        <p className="text-sm text-muted-foreground">{m.campaign_preview_subject({ subject: sample.subject })}</p>
      )}
      <p className="text-base break-words whitespace-pre-wrap">{sample.body}</p>
    </div>
  );
}

interface CampaignPreviewProps {
  studioSlug: string;
  campaignId: string;
  onSent: (campaign: Campaign) => void;
}

/**
 * Who the saved draft would reach now, the message as the first of them gets it, and the send. "Enviar"
 * waits while the preview is read again, so the count it confirms is always the latest one.
 */
function CampaignPreview({ studioSlug, campaignId, onSent }: CampaignPreviewProps): ReactElement {
  const preview = useQuery(previewQuery(studioSlug, campaignId));
  return (
    <section aria-labelledby="campaign-preview" className="flex max-w-(--container-prose) flex-col gap-6">
      <h2 id="campaign-preview" className="text-xl font-semibold">
        {m.campaign_preview_title()}
      </h2>
      {preview.isPending ? (
        <output className="text-base text-muted-foreground">{m.common_loading()}</output>
      ) : undefined}
      {preview.isError && !isStudioSwitch(preview.error) ? (
        <ErrorNote>{campaignFailureMessage(preview.error, () => m.campaign_preview_failed())}</ErrorNote>
      ) : undefined}
      {preview.isSuccess ? (
        <>
          <Counts preview={preview.data} />
          {preview.data.sample === undefined ? (
            <p className="text-base text-muted-foreground">{m.campaign_preview_no_sample()}</p>
          ) : (
            <Sample sample={preview.data.sample} />
          )}
          <div>
            <SendDialog
              studioSlug={studioSlug}
              campaignId={campaignId}
              eligible={preview.data.eligible}
              isDisabled={preview.isFetching}
              onSent={onSent}
            />
          </div>
        </>
      ) : undefined}
    </section>
  );
}

export type { CampaignPreviewProps };
export { CampaignPreview };
