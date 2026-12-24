import type { ComponentType, ReactElement, SVGProps } from "react";

import { Badge as ShadcnBadge } from "@/components/ui/badge.tsx";

type Tier = "bronze" | "silver" | "gold" | "black";
type Tone = "success" | "warning";
type BadgeIcon = ComponentType<SVGProps<SVGSVGElement>>;

/**
 * A tier badge prints the tier name and takes no children, so colour is never the only signal. `label`
 * replaces the fixed name with the studio's own name for the tier (`TierBadge`). A plain badge has no
 * tier and must say something; a `tone` also needs an icon, given by the caller so that a page that shows no
 * status loads none.
 */
type BadgeProps =
  | {
      tier: Tier;
      label?: string | undefined;
      tone?: never;
      icon?: never;
      children?: never;
      className?: string | undefined;
    }
  | { tone: Tone; icon: BadgeIcon; tier?: never; label?: never; children: string; className?: string | undefined }
  | {
      tier?: never;
      label?: never;
      tone?: never;
      icon?: never;
      children: string | number;
      className?: string | undefined;
    };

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
function Badge({ tier, label, tone, icon: Icon, children, className }: BadgeProps): ReactElement {
  return (
    <ShadcnBadge variant={tone ?? VARIANT[tier ?? "none"]} className={className}>
      {Icon === undefined ? undefined : <Icon aria-hidden="true" />}
      {tier === undefined ? children : (label ?? TIER_NAME[tier])}
    </ShadcnBadge>
  );
}

export type { BadgeProps, Tier };
export { Badge };
