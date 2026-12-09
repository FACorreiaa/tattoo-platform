import type { ReactElement, ReactNode } from "react";

import { m } from "@/paraglide/messages.js";

interface ShellProps {
  /** The navigation's content; the shell supplies the `nav` landmark around it. */
  nav: ReactNode;
  children: ReactNode;
}

const MAIN_ID = "conteudo";

/**
 * The console frame (DESIGN.md sections 5 and 8). A skip link is the first focusable element; then a
 * `header` holding the `nav`, and the `main` content capped at `container-page`. A top bar on phones,
 * a fixed sidebar from `lg` up. The sidebar is one surface step up from the canvas, with no border.
 */
function Shell({ nav, children }: ShellProps): ReactElement {
  return (
    <div className="flex min-h-dvh flex-col bg-canvas text-fg lg:flex-row">
      <a
        href={`#${MAIN_ID}`}
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-10 focus:inline-flex focus:min-h-11 focus:items-center focus:rounded-md focus:bg-surface-overlay focus:px-4 focus:text-base focus:font-medium focus:text-fg"
      >
        {m.shell_skip_to_content()}
      </a>
      <header className="bg-surface px-4 py-3 lg:sticky lg:top-0 lg:h-dvh lg:w-64 lg:shrink-0 lg:overflow-y-auto lg:px-4 lg:py-6">
        <nav>{nav}</nav>
      </header>
      <main id={MAIN_ID} className="flex-1 px-4 py-8 lg:px-12 lg:py-12">
        <div className="mx-auto w-full max-w-page">{children}</div>
      </main>
    </div>
  );
}

export type { ShellProps };
export { Shell };
