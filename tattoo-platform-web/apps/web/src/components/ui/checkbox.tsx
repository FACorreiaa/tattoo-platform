import { CheckIcon } from "lucide-react";
import { Checkbox as CheckboxPrimitive } from "radix-ui";
import * as React from "react";

import { cn } from "@/lib/cn.ts";

function Checkbox({ className, ...props }: React.ComponentProps<typeof CheckboxPrimitive.Root>) {
  return (
    <CheckboxPrimitive.Root
      data-slot="checkbox"
      className={cn(
        // Ours (DESIGN.md section 8): a 20 px `radius-sm` box, `input` border on `muted`, a `foreground`
        // tick when checked (the ink stays for the page's primary action), the shared focus ring.
        "peer size-5 shrink-0 rounded-sm border border-input bg-field text-foreground transition-colors duration-fast ease-out disabled:cursor-not-allowed disabled:text-subtle-foreground aria-invalid:border-destructive",
        className,
      )}
      {...props}
    >
      <CheckboxPrimitive.Indicator
        data-slot="checkbox-indicator"
        className="grid place-content-center text-current transition-none"
      >
        <CheckIcon className="size-4" />
      </CheckboxPrimitive.Indicator>
    </CheckboxPrimitive.Root>
  );
}

export { Checkbox };
