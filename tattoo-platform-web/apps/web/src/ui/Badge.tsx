import type { ReactElement } from "react";

import { Badge as ShadcnBadge } from "@/components/ui/badge.tsx";

type Tier = "bronze" | "silver" | "gold" | "black";

/**
 * A tier badge prints the tier name and takes no children, so colour is never the only signal. `label`
 * replaces the fixed name with the studio's own name for the tier (`TierBadge`). A plain badge has no
 * tier and must say something.
 */
type BadgeProps =
  | { tier: Tier; label?: string | undefined; children?: never; className?: string | undefined }
  | { tier?: never; label?: never; children: string | number; className?: string | undefined };

/** Tier names are proper nouns and are not translated (DESIGN.md section 2). */
const TIER_NAME: Record<Tier, string> = { bronze: "Bronze", silver: "Silver", gold: "Gold", black: "Black" };

/** Our tiers on the vendored badge's variants; a plain badge is its `secondary`. */
const VARIANT = {
  none: "secondary",
  bronze: "tierBronze",
  silver: "tierSilver",
  gold: "tierGold",
  black: "tierBlack",
} as const satisfies Record<Tier | "none", string>;

/** A static, non-interactive label. With a tier it always prints a name: `label`, or the tier's own. */
function Badge({ tier, label, children, className }: BadgeProps): ReactElement {
  return (
    <ShadcnBadge variant={VARIANT[tier ?? "none"]} className={className}>
      {tier === undefined ? children : (label ?? TIER_NAME[tier])}
    </ShadcnBadge>
  );
}

export type { BadgeProps, Tier };
export { Badge };
