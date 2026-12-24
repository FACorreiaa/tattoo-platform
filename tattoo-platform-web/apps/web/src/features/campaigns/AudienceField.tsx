import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useId } from "react";

import type { VipTier } from "@/features/vip/vipQueries.ts";
import { tiersQuery } from "@/features/vip/vipQueries.ts";
import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { ErrorIcon, ErrorNote } from "@/ui/ErrorNote.tsx";

interface Audience {
  tierIds: readonly string[];
  includeUntiered: boolean;
}

function TierOption({
  tier,
  isSelected,
  onToggle,
}: {
  tier: VipTier;
  isSelected: boolean;
  onToggle: (tierId: string, isSelected: boolean) => void;
}): ReactElement {
  const change = useCallback(
    (selected: boolean) => {
      onToggle(tier.id, selected);
    },
    [onToggle, tier.id],
  );
  return <Checkbox label={tier.name} isSelected={isSelected} onChange={change} />;
}

interface AudienceFieldProps extends Audience {
  studioSlug: string;
  onChange: (audience: Partial<Audience>) => void;
  error?: string | undefined;
}

/** Who the campaign is for: a checkbox per tier of the studio, and one for the clients with no tier. */
function AudienceField({ studioSlug, tierIds, includeUntiered, onChange, error }: AudienceFieldProps): ReactElement {
  const tiers = useQuery(tiersQuery(studioSlug));
  const errorId = useId();
  const toggle = useCallback(
    (tierId: string, selected: boolean) => {
      const others = tierIds.filter((id) => id !== tierId);
      onChange({ tierIds: selected ? [...others, tierId] : others });
    },
    [onChange, tierIds],
  );
  const untiered = useCallback(
    (selected: boolean) => {
      onChange({ includeUntiered: selected });
    },
    [onChange],
  );
  const invalid = error !== undefined && error !== "";
  return (
    <fieldset aria-describedby={invalid ? errorId : undefined} className="flex flex-col gap-1">
      <legend className="pb-2 text-sm font-medium text-muted-foreground">{m.campaign_audience_label()}</legend>
      {tiers.isPending ? <output className="text-sm text-muted-foreground">{m.common_loading()}</output> : undefined}
      {tiers.isError ? <ErrorNote>{m.campaign_tiers_failed()}</ErrorNote> : undefined}
      <div className="flex flex-wrap gap-x-8 gap-y-1">
        {tiers.data?.map((tier) => (
          <TierOption key={tier.id} tier={tier} isSelected={tierIds.includes(tier.id)} onToggle={toggle} />
        ))}
        <Checkbox label={m.campaign_audience_untiered()} isSelected={includeUntiered} onChange={untiered} />
      </div>
      {invalid ? (
        <p id={errorId} className="flex items-start gap-2 text-sm text-destructive">
          <ErrorIcon />
          <span>{error}</span>
        </p>
      ) : undefined}
    </fieldset>
  );
}

export type { Audience, AudienceFieldProps };
export { AudienceField };
