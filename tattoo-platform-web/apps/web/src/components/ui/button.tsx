import { cva } from "class-variance-authority";
import type { VariantProps } from "class-variance-authority";
import { Slot } from "radix-ui";
import * as React from "react";

import { cn } from "@/lib/cn.ts";

// Ours (DESIGN.md section 8): every size is at least 44 px; focus is the shared outline ring from base.css,
// not shadcn's `outline-none` and 3px ring; hover and press read the contract's own state colours; a
// disabled button shows `subtle-foreground` on `muted` with a not-allowed cursor; a press shrinks it by 2%
// unless the visitor asks for less motion; icons are 20 px; a label too long for a small phone with large
// text wraps, not shadcn's `whitespace-nowrap`. Each
// variant carries a 1px border (transparent unless drawn) so variants are the same size side by side.
const buttonVariants = cva(
  "relative inline-flex max-w-full shrink-0 items-center justify-center gap-2 rounded-md border border-transparent text-center font-sans text-base font-medium wrap-anywhere transition duration-fast ease-out disabled:cursor-not-allowed disabled:border-transparent disabled:bg-muted disabled:text-subtle-foreground aria-invalid:border-destructive motion-safe:not-disabled:not-aria-disabled:active:scale-98 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-5",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:bg-primary-hover active:bg-primary-pressed",
        outline: "border-input bg-transparent text-foreground hover:bg-accent active:bg-popover",
        secondary: "bg-secondary text-secondary-foreground hover:border-input active:bg-popover",
        // Ours: disabled stays bare, so a row of icon buttons has no grey box in it.
        ghost: "bg-transparent text-foreground hover:bg-accent active:bg-popover disabled:bg-transparent",
        link: "px-0 text-primary-text underline-offset-4 hover:underline",
      },
      size: {
        default: "min-h-11 px-4 py-2",
        lg: "min-h-12 px-6 py-2",
        icon: "size-11",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

function Button({
  className,
  variant = "default",
  size = "default",
  asChild = false,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean;
  }) {
  const Comp = asChild ? Slot.Root : "button";

  return (
    <Comp
      data-slot="button"
      data-variant={variant}
      data-size={size}
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  );
}

export { Button, buttonVariants };
