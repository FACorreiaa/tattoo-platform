import { cva } from "class-variance-authority";
import type { VariantProps } from "class-variance-authority";
import { Toggle as TogglePrimitive } from "radix-ui";
import * as React from "react";

import { cn } from "@/lib/cn.ts";

const toggleVariants = cva(
  // Ours: 44 px; `muted-foreground` text that lifts to `foreground` on hover; on, a `muted` fill with
  // `primary-text` at weight 600, so the state is not carried by colour alone (DESIGN.md section 8).
  "inline-flex items-center justify-center gap-2 rounded-md text-base font-medium whitespace-nowrap text-muted-foreground transition-colors duration-fast ease-out hover:text-foreground disabled:cursor-not-allowed disabled:text-subtle-foreground data-[state=on]:bg-muted data-[state=on]:font-semibold data-[state=on]:text-primary-text [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-5",
  {
    variants: {
      variant: {
        default: "bg-transparent",
        outline: "border border-input bg-transparent",
      },
      size: {
        default: "min-h-11 min-w-11 px-4",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

function Toggle({
  className,
  variant,
  size,
  ...props
}: React.ComponentProps<typeof TogglePrimitive.Root> & VariantProps<typeof toggleVariants>) {
  return (
    <TogglePrimitive.Root data-slot="toggle" className={cn(toggleVariants({ variant, size, className }))} {...props} />
  );
}

export { Toggle, toggleVariants };
