import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { PortfolioGate } from "./PortfolioGate.tsx";
import { PortfolioList } from "./PortfolioList.tsx";

function Posts(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.portfolio_title()} · ${studio.name}`);
  return <PortfolioList studioSlug={studio.slug} />;
}

/** `/app/portfolio`: the studio's posts, for staff and for a guest during their spot. */
function PortfolioPage(): ReactElement {
  return (
    <PortfolioGate>
      <Posts />
    </PortfolioGate>
  );
}

export { PortfolioPage };
