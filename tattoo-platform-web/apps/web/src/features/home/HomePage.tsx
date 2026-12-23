import type { ReactElement } from "react";

import { ClientList } from "@/features/clients/ClientList.tsx";
import { ClientsPage } from "@/features/clients/ClientsPage.tsx";
import { standing, useActiveSession, useUploadsAvailable } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { HomeTitle } from "./HomeTitle.tsx";
import { RecentPosts } from "./RecentPosts.tsx";
import { StaffSections } from "./StaffSections.tsx";

/**
 * The console home (Task 10, a draft for the owner's verdict): the studio's name with a link to its public
 * page, then for staff today's sessions and the new tattoo requests, then the newest published posts, then the
 * client list as `/app` showed it before, under a section title so the home keeps one page title and one
 * primary action.
 */
function PortfolioHome(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  useDocumentTitle(`${m.nav_home()} · ${studio.name}`);
  return (
    <div className="flex flex-col gap-12">
      <HomeTitle studio={studio} />
      {standing(session).role === "guest" ? undefined : <StaffSections studioSlug={studio.slug} />}
      <RecentPosts studioSlug={studio.slug} />
      <ClientList studioSlug={studio.slug} onSessionLost={useRecheckSession()} section />
    </div>
  );
}

/**
 * `/app`. While the server cannot take uploads the home is the client list, its own title and primary
 * action included, as before the portfolio (ruling T26): no posts strip, and no `GET /posts`.
 */
function HomePage(): ReactElement {
  return useUploadsAvailable() ? <PortfolioHome /> : <ClientsPage />;
}

export { HomePage };
