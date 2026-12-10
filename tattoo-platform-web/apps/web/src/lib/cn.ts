import type { ClassValue } from "clsx";
import { clsx } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

/**
 * tailwind-merge only knows Tailwind's default scale. These are the token names it would otherwise
 * misread (`shadow-overlay` as a shadow colour) or not group at all (`duration-fast`), so a later
 * class would not replace an earlier one.
 */
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      shadow: ["overlay"],
      tracking: ["display", "caps"],
      container: ["page"],
    },
    classGroups: {
      duration: [{ duration: ["fast", "base", "slow"] }],
    },
  },
});

/** Join class names and let a later Tailwind class win over an earlier one in the same group. */
function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}

export { cn };
