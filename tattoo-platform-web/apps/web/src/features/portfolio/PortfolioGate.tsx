import type { ReactElement } from "react";

import { useActiveSession, useUploadsAvailable } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

/** The portfolio while the server cannot take uploads: a calm note, and nothing asked of the API. */
function PortfolioUnavailable(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.portfolio_title()} · ${studio.name}`);
  return (
    <section aria-labelledby="portfolio-title" className="flex max-w-(--container-prose) flex-col gap-4">
      <h1 id="portfolio-title" className={CONSOLE_TITLE}>
        {m.portfolio_title()}
      </h1>
      <p className="text-base text-muted-foreground">{m.portfolio_unavailable()}</p>
    </section>
  );
}

/**
 * Every `/app/portfolio` page, reached by its address while the server cannot take uploads, says so calmly
 * instead (ruling T26): a post needs an image, so nothing there could be saved.
 */
function PortfolioGate({ children }: { children: ReactElement }): ReactElement {
  return useUploadsAvailable() ? children : <PortfolioUnavailable />;
}

export { PortfolioGate };
