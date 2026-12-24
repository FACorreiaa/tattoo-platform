import { useLocation } from "@tanstack/react-router";

import { cn } from "@/lib/cn.ts";

const CURRENT = "bg-muted font-semibold text-primary-text";
const OTHER = "font-medium text-muted-foreground hover:bg-accent hover:text-foreground";

/** A row in the sidebar or the sheet, and a tab at a phone's foot. */
const SHAPE = {
  row: "min-h-11 gap-3 px-3 text-base",
  tab: "relative min-h-14 flex-col justify-start gap-1 px-0.5 py-2 text-center text-xs hyphens-auto wrap-anywhere",
} as const;

type NavShape = keyof typeof SHAPE;

/** The look of a navigation entry, for the links and for the "Mais" button beside them. */
function navStyles(shape: NavShape, current: boolean): string {
  return cn(
    "flex w-full items-center rounded-md whitespace-normal transition-colors duration-fast ease-out",
    SHAPE[shape],
    current ? CURRENT : OTHER,
  );
}

function usePathname(): string {
  return useLocation({ select: (location) => location.pathname });
}

export type { NavShape };
export { navStyles, usePathname };
