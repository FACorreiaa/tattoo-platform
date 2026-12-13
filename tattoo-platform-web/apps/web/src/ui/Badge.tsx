import { cva } from "class-variance-authority";
import type { ReactElement } from "react";

import { cn } from "@/lib/cn.ts";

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

// Every badge carries a 1px border, coloured only on Black, so all four are the same size.
const badge = cva(
  "inline-flex items-center rounded-sm border px-2 py-0.5 text-xs font-semibold tracking-caps uppercase",
  {
    variants: {
      tier: {
        none: "border-transparent bg-surface-overlay text-fg-muted",
        bronze: "border-transparent bg-tier-bronze text-on-accent",
        silver: "border-transparent bg-tier-silver text-on-accent",
        gold: "border-transparent bg-tier-gold text-on-accent",
        black: "border-line-strong bg-tier-black text-fg",
      },
    },
  },
);

/** A static, non-interactive label. With a tier it always prints a name: `label`, or the tier's own. */
function Badge({ tier, label, children, className }: BadgeProps): ReactElement {
  return (
    <span className={cn(badge({ tier: tier ?? "none" }), className)}>
      {tier === undefined ? children : (label ?? TIER_NAME[tier])}
    </span>
  );
}

export type { BadgeProps, Tier };
export { Badge };
