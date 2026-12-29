import { cva } from "class-variance-authority";
import type { VariantProps } from "class-variance-authority";
import { Slot } from "radix-ui";
import * as React from "react";

import { cn } from "@/lib/cn.ts";

const badgeVariants = cva(
  // Ours (DESIGN.md section 8, Badge): text-xs, weight 600, caps tracking, uppercase, `radius-sm` (no pills),
  // 2 px by 8 px. Badges are not interactive. A long one wraps, not shadcn's `whitespace-nowrap`.
  "inline-flex w-fit max-w-full shrink-0 items-center justify-center gap-1 overflow-hidden rounded-sm border border-transparent px-2 py-0.5 text-center text-xs font-semibold tracking-caps wrap-anywhere uppercase [&>svg]:pointer-events-none [&>svg]:size-3",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground",
        secondary: "bg-muted text-muted-foreground",
        success: "bg-muted text-success",
        warning: "bg-muted text-warning",
        destructive: "bg-destructive text-destructive-foreground",
        outline: "border-input text-foreground",
        tierBronze: "bg-tier-bronze text-tier-foreground",
        tierSilver: "bg-tier-silver text-tier-foreground",
        tierGold: "bg-tier-gold text-tier-foreground",
        tierBlack: "border-input bg-tier-black text-tier-black-foreground",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
);

function Badge({
  className,
  variant = "default",
  asChild = false,
  ...props
}: React.ComponentProps<"span"> & VariantProps<typeof badgeVariants> & { asChild?: boolean }) {
  const Comp = asChild ? Slot.Root : "span";

  return (
    <Comp data-slot="badge" data-variant={variant} className={cn(badgeVariants({ variant }), className)} {...props} />
  );
}

export { Badge, badgeVariants };
