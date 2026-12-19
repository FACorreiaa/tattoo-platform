import { Progress as ProgressPrimitive } from "radix-ui";
import * as React from "react";

// Ours: our `cn` (the CLI's `cn` alias would install a bogus package).
import { cn } from "@/lib/cn.ts";

// Ours: named, for the lint's magic-number rule.
const FULL = 100;

function Progress({ className, value, ...props }: React.ComponentProps<typeof ProgressPrimitive.Root>) {
  // Ours: memoised, and `??` for upstream's `||` (a value of 0 is 0 either way).
  const indicatorStyle = React.useMemo(() => ({ transform: `translateX(-${FULL - (value ?? 0)}%)` }), [value]);
  return (
    <ProgressPrimitive.Root
      data-slot="progress"
      value={value}
      className={cn(
        // Ours (DESIGN.md sections 3 and 7): the track is the `muted` surface, not the ink at 20%; corners
        // are `radius-sm`, never a pill.
        "relative h-2 w-full overflow-hidden rounded-sm bg-muted",
        className,
      )}
      {...props}
    >
      <ProgressPrimitive.Indicator
        data-slot="progress-indicator"
        // Ours (DESIGN.md sections 1 and 10): `foreground`, not `primary`, because the ink fills only the
        // screen's one primary action; it moves by `transform` at `duration-base`, never `transition-all`.
        className="h-full w-full flex-1 bg-foreground transition-transform duration-base ease-out"
        style={indicatorStyle}
      />
    </ProgressPrimitive.Root>
  );
}

export { Progress };
