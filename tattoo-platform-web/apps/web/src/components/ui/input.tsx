import * as React from "react";

import { cn } from "@/lib/cn.ts";

function Input({ className, type, ...props }: React.ComponentProps<"input">) {
  return (
    <input
      type={type}
      data-slot="input"
      className={cn(
        // Ours (DESIGN.md section 8, TextField): 44 px, `muted` fill, `input` border, 16 px text (no iOS
        // zoom), the shared focus ring, a `destructive` border when invalid, never a fill.
        "min-h-11 w-full min-w-0 rounded-md border border-input bg-muted px-3 text-base text-foreground transition-colors duration-fast ease-out selection:bg-primary selection:text-primary-foreground file:inline-flex file:border-0 file:bg-transparent file:text-sm file:font-medium file:text-foreground placeholder:text-subtle-foreground disabled:cursor-not-allowed disabled:text-subtle-foreground",
        "aria-invalid:border-destructive",
        className,
      )}
      {...props}
    />
  );
}

export { Input };
