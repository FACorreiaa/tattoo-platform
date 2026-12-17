import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { CampaignFields } from "./CampaignFields.tsx";
import { CampaignPreview } from "./CampaignPreview.tsx";
import type { Campaign } from "./campaignQueries.ts";
import { useComposer } from "./useComposer.ts";

interface CampaignComposerProps {
  studioSlug: string;
  /** A saved draft to go on with; absent for a new campaign. */
  campaign?: Campaign | undefined;
  /** After each save: the first one gives the new draft its id. */
  onSaved: (campaign: Campaign) => void;
  onSent: (campaign: Campaign) => void;
}

/**
 * Composes a campaign: kind and channel (the text starts from their template until the member types),
 * name, audience, the subject for email, the message with its placeholder chips, the spot of a guest-spot
 * campaign and the link of a new post. "Guardar rascunho" saves it and shows who it would reach; "Enviar"
 * sends exactly what was saved, so any later change hides the preview until it is saved again.
 */
function CampaignComposer({ studioSlug, campaign, onSaved, onSent }: CampaignComposerProps): ReactElement {
  const composer = useComposer({ studioSlug, campaign, onSaved });
  const { savedId, dirty, failure, save, submit } = composer;
  const previewing = savedId !== undefined && !dirty;
  return (
    <div className="flex flex-col gap-12">
      <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-6">
        <CampaignFields composer={composer} studioSlug={studioSlug} />
        {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
        <div className="flex flex-wrap items-center gap-4">
          <Button type="submit" variant={previewing ? "ghost" : "primary"} isPending={save.isPending}>
            {m.campaign_save()}
          </Button>
          {savedId !== undefined && dirty ? (
            <p className="text-sm text-muted-foreground">{m.campaign_preview_stale()}</p>
          ) : undefined}
        </div>
      </form>
      {previewing ? <CampaignPreview studioSlug={studioSlug} campaignId={savedId} onSent={onSent} /> : undefined}
    </div>
  );
}

export type { CampaignComposerProps };
export { CampaignComposer };
