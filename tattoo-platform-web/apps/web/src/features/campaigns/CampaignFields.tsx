import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Select } from "@/ui/Select.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { AudienceField } from "./AudienceField.tsx";
import { BodyField } from "./BodyField.tsx";
import { CHANNEL_LABELS, CHANNELS, KIND_LABELS, KINDS } from "./campaignQueries.ts";
import { SpotField } from "./SpotField.tsx";
import type { Composer } from "./useComposer.ts";
import { linkApplies } from "./useComposer.ts";

/** One `onChange` per field, so the controls keep their identity between renders. */
function useHandlers(
  change: Composer["change"],
): Record<"onKind" | "onChannel" | "onName" | "onSubject" | "onBody" | "onSpot" | "onLink", (value: string) => void> {
  return useMemo(
    () => ({
      onKind: (value) => {
        change({ kind: KINDS.find((kind) => kind === value) ?? "promo" });
      },
      onChannel: (value) => {
        change({ channel: CHANNELS.find((channel) => channel === value) ?? "email" });
      },
      onName: (name) => {
        change({ name });
      },
      onSubject: (subject) => {
        change({ subject });
      },
      onBody: (body) => {
        change({ body });
      },
      onSpot: (guestSpotId) => {
        change({ guestSpotId });
      },
      onLink: (linkUrl) => {
        change({ linkUrl });
      },
    }),
    [change],
  );
}

/** The composer's fields, each with its error from the checks or the API. */
function CampaignFields({ composer, studioSlug }: { composer: Composer; studioSlug: string }): ReactElement {
  const { draft, shown, change, errors } = composer;
  const { onKind, onChannel, onName, onSubject, onBody, onSpot, onLink } = useHandlers(change);
  const kinds = useMemo(() => KINDS.map((kind) => ({ value: kind, label: KIND_LABELS[kind]() })), []);
  const channels = useMemo(() => CHANNELS.map((value) => ({ value, label: CHANNEL_LABELS[value]() })), []);
  const audience = useCallback(
    (patch: Partial<Pick<Composer["draft"], "tierIds" | "includeUntiered">>) => {
      change(patch);
    },
    [change],
  );
  return (
    <>
      <div className="grid gap-6 sm:grid-cols-2">
        <Select label={m.campaign_kind_label()} value={draft.kind} onChange={onKind} options={kinds} />
        <Select label={m.campaign_channel_label()} value={draft.channel} onChange={onChannel} options={channels} />
      </div>
      <TextField
        label={m.campaign_name_label()}
        description={m.campaign_name_description()}
        autoComplete="off"
        value={draft.name}
        onChange={onName}
        error={errors.name}
      />
      <AudienceField
        studioSlug={studioSlug}
        tierIds={draft.tierIds}
        includeUntiered={draft.includeUntiered}
        onChange={audience}
        error={errors.audience}
      />
      {draft.kind === "guest_spot" ? (
        <SpotField studioSlug={studioSlug} value={draft.guestSpotId} onChange={onSpot} error={errors.spot} />
      ) : undefined}
      {draft.channel === "email" ? (
        <TextField
          label={m.campaign_subject_label()}
          autoComplete="off"
          value={shown.subject}
          onChange={onSubject}
          error={errors.subject}
        />
      ) : undefined}
      <BodyField value={shown.body} onChange={onBody} kind={draft.kind} error={errors.body} />
      {linkApplies(draft.kind, shown.body) ? (
        <TextField
          label={m.campaign_link_label()}
          description={m.campaign_link_description()}
          type="url"
          inputMode="url"
          autoComplete="url"
          value={draft.linkUrl}
          onChange={onLink}
          error={errors.link}
        />
      ) : undefined}
    </>
  );
}

export { CampaignFields };
