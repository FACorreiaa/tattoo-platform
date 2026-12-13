import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { SubmitEvent } from "react";
import { useCallback, useState } from "react";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { Campaign, CampaignChannel, CampaignInput, CampaignKind } from "./campaignQueries.ts";
import {
  campaignFailureMessage,
  campaignQuery,
  campaignsKey,
  defaultsQuery,
  previewQuery,
  saveCampaign,
} from "./campaignQueries.ts";

type Field = "name" | "subject" | "body" | "link" | "spot" | "audience";
type FieldErrors = Partial<Record<Field, string>>;

/** Each 422 the composer can get, in words. The API's own message is for developers and never shown. */
const CODE_TEXTS: Readonly<Record<string, () => string>> = {
  unknown_placeholder: () => m.campaign_error_unknown_placeholder(),
  tier_placeholder_needs_tiers: () => m.campaign_error_tier_placeholder(),
  discount_placeholder_needs_discount: () => m.campaign_error_discount_placeholder(),
  guest_placeholder_needs_spot: () => m.campaign_error_guest_placeholder(),
  invalid_body: () => m.campaign_error_body(),
  invalid_name: () => m.campaign_error_name(),
  invalid_subject: () => m.campaign_error_subject(),
  link_needed: () => m.campaign_error_link_needed(),
  invalid_link: () => m.campaign_error_link(),
  spot_not_announceable: () => m.campaign_error_spot(),
  invalid_audience: () => m.campaign_error_audience(),
};

/** The refusals that belong to one field (ruling C4); any other is said below the form. */
const FIELD_OF_CODE: Readonly<Record<string, Field>> = {
  unknown_placeholder: "body",
  tier_placeholder_needs_tiers: "body",
  discount_placeholder_needs_discount: "body",
  guest_placeholder_needs_spot: "body",
  invalid_body: "body",
  invalid_name: "name",
  invalid_subject: "subject",
  link_needed: "link",
  invalid_link: "link",
  spot_not_announceable: "spot",
  invalid_audience: "audience",
};

interface Draft {
  kind: CampaignKind;
  channel: CampaignChannel;
  name: string;
  tierIds: readonly string[];
  includeUntiered: boolean;
  /** Undefined until the member types one: the template's text shows meanwhile. */
  subject: string | undefined;
  body: string | undefined;
  guestSpotId: string;
  linkUrl: string;
}

/** The subject and body as shown: the member's own text, or the template's while they have typed none. */
interface Shown {
  subject: string;
  body: string;
}

const BLANK: Draft = {
  kind: "promo",
  channel: "email",
  name: "",
  tierIds: [],
  includeUntiered: false,
  subject: undefined,
  body: undefined,
  guestSpotId: "",
  linkUrl: "",
};

function draftOf(campaign: Campaign): Draft {
  return {
    kind: campaign.kind,
    channel: campaign.channel,
    name: campaign.name,
    tierIds: campaign.audience.tierIds,
    includeUntiered: campaign.audience.includeUntiered,
    subject: campaign.subject,
    body: campaign.body,
    guestSpotId: campaign.guestSpotId ?? "",
    linkUrl: campaign.linkUrl ?? "",
  };
}

/**
 * A link is asked for on a new post, and wherever the message uses `{link}`: in the body, or in an
 * email's subject, as the API counts it. A WhatsApp message has no subject.
 */
function linkApplies(draft: Pick<Draft, "kind" | "channel">, shown: Shown): boolean {
  return (
    draft.kind === "new_post" ||
    shown.body.includes("{link}") ||
    (draft.channel === "email" && shown.subject.includes("{link}"))
  );
}

/** What is plainly missing, said as the API would refuse it; the API checks the rest. */
function problems(draft: Draft, shown: Shown): FieldErrors {
  const found: FieldErrors = {};
  if (draft.name.trim() === "") {
    found.name = m.campaign_error_name();
  }
  if (draft.channel === "email" && shown.subject.trim() === "") {
    found.subject = m.campaign_error_subject();
  }
  if (shown.body.trim() === "") {
    found.body = m.campaign_error_body();
  }
  if (draft.tierIds.length === 0 && !draft.includeUntiered) {
    found.audience = m.campaign_error_audience();
  }
  if (draft.kind === "new_post" && draft.linkUrl.trim() === "") {
    found.link = m.campaign_error_link_needed();
  }
  if (draft.kind === "guest_spot" && draft.guestSpotId === "") {
    found.spot = m.campaign_error_spot();
  }
  return found;
}

/** The body for the API: the subject only for email, the spot only for a guest spot, the link where it applies. */
function toInput(draft: Draft, shown: Shown): CampaignInput {
  const link = draft.linkUrl.trim();
  return {
    kind: draft.kind,
    channel: draft.channel,
    name: draft.name.trim(),
    audience: { tierIds: [...draft.tierIds], includeUntiered: draft.includeUntiered },
    body: shown.body,
    ...(draft.channel === "email" ? { subject: shown.subject } : {}),
    ...(draft.kind === "guest_spot" && draft.guestSpotId !== "" ? { guestSpotId: draft.guestSpotId } : {}),
    ...(linkApplies(draft, shown) && link !== "" ? { linkUrl: link } : {}),
  };
}

/** The API's refusal at the field that owns it, in words; empty when no field owns it. */
function apiErrors(error: Error | null): FieldErrors {
  const code = codeOf(error) ?? "";
  const field = FIELD_OF_CODE[code];
  const said = CODE_TEXTS[code];
  return field === undefined || said === undefined ? {} : { [field]: said() };
}

/** A refusal that no field owns, in words; undefined for none, or for a studio switched elsewhere. */
function failureOf(error: Error | null): string | undefined {
  if (error === null || isStudioSwitch(error) || FIELD_OF_CODE[codeOf(error) ?? ""] !== undefined) {
    return undefined;
  }
  return campaignFailureMessage(error, () => m.campaign_save_failed());
}

type SaveMutation = UseMutationResult<Campaign, Error, CampaignInput>;

/**
 * The first save creates the draft (POST); every later one replaces it (PUT). The preview of what was
 * saved before is dropped, not only marked stale, so the panel shows "loading" until the new counts
 * arrive and never offers a send against the old audience.
 */
function useSave(studioSlug: string, savedId: string | undefined, saved: (campaign: Campaign) => void): SaveMutation {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input) => saveCampaign(input, savedId),
    onSuccess: (campaign) => {
      queryClient.setQueryData(campaignQuery(studioSlug, campaign.id).queryKey, campaign);
      void queryClient.resetQueries({ queryKey: previewQuery(studioSlug, campaign.id).queryKey });
      void queryClient.invalidateQueries({ queryKey: campaignsKey(studioSlug) });
      saved(campaign);
    },
  });
}

interface ComposerOptions {
  studioSlug: string;
  /** A saved draft to go on with; absent for a new campaign. */
  campaign?: Campaign | undefined;
  onSaved: (campaign: Campaign) => void;
}

interface Composer {
  draft: Draft;
  shown: Shown;
  change: (patch: Partial<Draft>) => void;
  submit: (event: SubmitEvent<HTMLFormElement>) => void;
  errors: FieldErrors;
  failure: string | undefined;
  save: SaveMutation;
  /** The draft's id once it has been saved. */
  savedId: string | undefined;
  /** Changed since the last save: the preview no longer matches, and nothing can be sent. */
  dirty: boolean;
}

/** The draft, its template, its checks once a save was tried, and the save. */
function useComposer({ studioSlug, campaign, onSaved }: ComposerOptions): Composer {
  const [draft, setDraft] = useState<Draft>(() => (campaign === undefined ? BLANK : draftOf(campaign)));
  const [savedId, setSavedId] = useState(campaign?.id);
  const [dirty, setDirty] = useState(false);
  const [checked, setChecked] = useState(false);
  const needsTemplate = draft.body === undefined || (draft.channel === "email" && draft.subject === undefined);
  const template = useQuery({ ...defaultsQuery(studioSlug, draft.kind, draft.channel), enabled: needsTemplate });
  const shown: Shown = {
    subject: draft.subject ?? template.data?.subject ?? "",
    body: draft.body ?? template.data?.body ?? "",
  };
  const save = useSave(studioSlug, savedId, (stored) => {
    setDraft(draftOf(stored));
    setSavedId(stored.id);
    setDirty(false);
    setChecked(false);
    onSaved(stored);
  });
  const { mutate, reset } = save;
  const flight = useSingleFlight();
  const change = useCallback(
    (patch: Partial<Draft>) => {
      setDraft((current) => ({ ...current, ...patch }));
      setDirty(true);
      reset();
    },
    [reset],
  );
  const submit = (event: SubmitEvent<HTMLFormElement>): void => {
    event.preventDefault();
    setChecked(true);
    // Once: Enter in the only text field submits again while the first save is on its way.
    if (Object.keys(problems(draft, shown)).length === 0 && flight.begin()) {
      mutate(toInput(draft, shown), { onSettled: flight.end });
    }
  };
  const errors = { ...apiErrors(save.error), ...(checked ? problems(draft, shown) : {}) };
  return { draft, shown, change, submit, errors, failure: failureOf(save.error), save, savedId, dirty };
}

export type { Composer, Draft, FieldErrors, Shown };
export { linkApplies, useComposer };
