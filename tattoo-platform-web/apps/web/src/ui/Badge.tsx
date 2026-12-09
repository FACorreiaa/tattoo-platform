import { cva } from "class-variance-authority";
import type { ReactElement, ReactNode } from "react";

import { cn } from "@/lib/cn.ts";

type Tier = "bronze" | "silver" | "gold" | "black";

interface BadgeProps {
  /** A VIP tier: its colour, and its name when there are no children. */
  tier?: Tier | undefined;
  children?: ReactNode;
  className?: string | undefined;
}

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

/** A static label. With a tier it always prints the tier name, so colour is never the only signal. */
function Badge({ tier, children, className }: BadgeProps): ReactElement {
  return (
    <span className={cn(badge({ tier: tier ?? "none" }), className)}>
      {children ?? (tier === undefined ? undefined : TIER_NAME[tier])}
    </span>
  );
}

export type { BadgeProps, Tier };
export { Badge };
