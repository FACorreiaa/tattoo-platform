import type { ReactElement, ReactNode } from "react";

import { m } from "@/paraglide/messages.js";

import { MAIN_ID } from "./mainId.ts";
import { useMediaQuery } from "./useMediaQuery.ts";

interface ShellProps {
  /** Where a brand would go: the studio's logo and name (DESIGN.md: there is no product wordmark). */
  brand: ReactNode;
  /** The sidebar's navigation; the shell supplies the `nav` landmark around it. Left out when there is nowhere to go. */
  nav?: ReactNode;
  /** The tab bar at the foot of a phone, with its own landmark. Left out when there is nowhere to go. */
  tabs?: ReactNode;
  /** The person's own menu: at the foot of the sidebar, and in a phone's top bar. */
  account: ReactNode;
  children: ReactNode;
}

/** Tailwind's `lg`, the breakpoint DESIGN.md section 5 switches the console layout at. */
const DESKTOP = "(min-width: 64rem)";

function SkipLink(): ReactElement {
  return (
    <a
      href={`#${MAIN_ID}`}
      className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-30 focus:inline-flex focus:min-h-11 focus:items-center focus:rounded-md focus:bg-popover focus:px-4 focus:text-base focus:font-medium focus:text-foreground"
    >
      {m.shell_skip_to_content()}
    </a>
  );
}

/**
 * The console frame (DESIGN.md sections 5 and 8). A skip link is the first focusable element. From `lg` up, a
 * fixed sidebar one surface step above the canvas holds the studio, the `nav`, which scrolls by itself on a short
 * screen, and the account. Below it, a top bar holds the studio and the account, and the tabs stay at the foot of
 * the screen: `sticky`, so they take their own room and never cover the end of a page, and `data-tab-bar` keeps
 * what has focus clear of them (base.css). Only one of the two is mounted, so nothing in them renders twice.
 */
function Shell({ brand, nav, tabs, account, children }: ShellProps): ReactElement {
  const desktop = useMediaQuery(DESKTOP);
  const content = (
    <main
      id={MAIN_ID}
      tabIndex={-1}
      className="min-w-0 flex-1 px-4 py-8 outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring focus-visible:outline-solid lg:px-12 lg:py-12"
    >
      <div className="mx-auto w-full max-w-page">{children}</div>
    </main>
  );
  if (desktop) {
    return (
      <div className="flex min-h-dvh bg-background text-foreground">
        <SkipLink />
        <header className="sticky top-0 flex h-dvh w-64 shrink-0 flex-col gap-6 bg-card py-6">
          <div className="px-4">{brand}</div>
          {nav === undefined ? undefined : (
            <nav aria-label={m.shell_nav_label()} className="min-h-0 flex-1 overflow-y-auto px-4 py-1">
              {nav}
            </nav>
          )}
          <div className="mt-auto flex flex-col gap-3 px-4">{account}</div>
        </header>
        {content}
      </div>
    );
  }
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <SkipLink />
      <header className="flex flex-wrap items-center gap-2 bg-card py-2 pr-1 pl-4">
        <div className="min-w-0 flex-1 basis-0">{brand}</div>
        {account}
      </header>
      {content}
      {tabs === undefined ? undefined : (
        <div
          data-tab-bar=""
          className="sticky bottom-0 z-10 border-t border-border bg-card px-1 pt-1 pb-(--tab-bar-gap)"
        >
          {tabs}
        </div>
      )}
    </div>
  );
}

export type { ShellProps };
export { Shell };
