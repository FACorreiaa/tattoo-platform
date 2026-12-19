import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { ClientList } from "@/features/clients/ClientList.tsx";
import { ClientsPage } from "@/features/clients/ClientsPage.tsx";
import { useActiveSession, useUploadsAvailable } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { RecentPosts } from "./RecentPosts.tsx";

/**
 * The console home (Task 10, a draft for the owner's verdict): the studio's name with a link to its public
 * page, then the newest published posts, then the client list as `/app` showed it before, under a section
 * title so the home keeps one page title and one primary action.
 */
function PortfolioHome(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.nav_home()} · ${studio.name}`);
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  return (
    <div className="flex flex-col gap-12">
      <div className="flex flex-col items-start gap-1">
        <h1 className={CONSOLE_TITLE}>{studio.name}</h1>
        <Link
          to="/$slug"
          params={params}
          className="inline-flex min-h-11 items-center font-medium text-primary-text underline underline-offset-4"
        >
          {m.profile_view_page()}
        </Link>
      </div>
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
