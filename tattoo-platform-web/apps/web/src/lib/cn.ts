import type { ClassValue } from "clsx";
import { clsx } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

/**
 * tailwind-merge only knows Tailwind's default scale. These are the token names it would otherwise
 * not group at all (`duration-fast`, `tracking-caps`), so a later class would not replace an earlier one.
 * Colours need no entry: tailwind-merge reads any unknown `bg-`/`text-` value (`text-subtle-foreground`)
 * as a colour, and the shadows are Tailwind's own names.
 */
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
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
