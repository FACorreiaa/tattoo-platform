import * as React from "react";

import { cn } from "@/lib/cn.ts";

function Textarea({ className, ...props }: React.ComponentProps<"textarea">) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        // Ours: as Input (DESIGN.md section 8), growing with its content from three lines.
        "flex field-sizing-content min-h-24 w-full rounded-md border border-input bg-muted px-3 py-2 text-base text-foreground transition-colors duration-fast ease-out placeholder:text-subtle-foreground disabled:cursor-not-allowed disabled:text-subtle-foreground aria-invalid:border-destructive",
        className,
      )}
      {...props}
    />
  );
}

export { Textarea };
