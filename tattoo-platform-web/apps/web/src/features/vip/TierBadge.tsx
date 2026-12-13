import type { components } from "@tp/api-client";
import type { ReactElement } from "react";

import type { Tier } from "@/ui/Badge.tsx";
import { Badge } from "@/ui/Badge.tsx";

type TierRef = components["schemas"]["TierRef"];

/** Ranks run 1 to 4, lowest first; each takes its DESIGN.md token, whatever the studio named it. */
const TOKEN_BY_RANK: Readonly<Record<number, Tier>> = { 1: "bronze", 2: "silver", 3: "gold", 4: "black" };

interface TierBadgeProps {
  /** A client's tier as the API sends it; null (no tier, or a guest asking) renders nothing. */
  tier: TierRef | null | undefined;
  className?: string | undefined;
}

/**
 * The studio's name for the tier on its rank's token colour. Tier names are proper nouns and are not
 * translated (DESIGN.md section 2). Every label pairing is one DESIGN.md lists at 4.5:1 or more.
 */
function TierBadge({ tier, className }: TierBadgeProps): ReactElement | undefined {
  if (tier === null || tier === undefined) {
    return undefined;
  }
  const token = TOKEN_BY_RANK[tier.rank];
  return token === undefined ? (
    <Badge className={className}>{tier.name}</Badge>
  ) : (
    <Badge tier={token} label={tier.name} className={className} />
  );
}

export type { TierBadgeProps, TierRef };
export { TierBadge };
