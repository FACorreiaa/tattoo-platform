import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { PortfolioList } from "./PortfolioList.tsx";

/** `/app/portfolio`: the studio's posts, for staff and for a guest during their spot. */
function PortfolioPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.portfolio_title()} · ${studio.name}`);
  return <PortfolioList studioSlug={studio.slug} />;
}

export { PortfolioPage };
