import type { ComponentType, ReactElement, ReactNode } from "react";

import { MAIN_ID } from "./mainId.ts";

interface CenteredPageProps {
  /** Top right, above the content: the locale switcher. A component, rendered once. */
  corner: ComponentType;
  children: ReactNode;
}

/**
 * A page with one job and no navigation: signing in, the link check, choosing a studio, "no studio
 * yet". One narrow column, set high rather than centred, so a phone keyboard does not cover it.
 */
function CenteredPage({ corner: Corner, children }: CenteredPageProps): ReactElement {
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <header className="flex justify-end px-4 py-3 sm:px-6 sm:py-4">
        <Corner />
      </header>
      <main id={MAIN_ID} className="flex-1 px-4 pt-8 pb-16 sm:px-6 sm:pt-16">
        <div className="mx-auto flex w-full max-w-md flex-col gap-8">{children}</div>
      </main>
    </div>
  );
}

export type { CenteredPageProps };
export { CenteredPage };
