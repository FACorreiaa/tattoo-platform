import type { ReactElement } from "react";

import { standing, useActiveSession, useUploadsAvailable } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { HomeTitle } from "./HomeTitle.tsx";
import { LateClientList, LateClientsPage } from "./LateClients.tsx";
import { RecentPosts } from "./RecentPosts.tsx";
import { StaffSections } from "./StaffSections.tsx";

/**
 * The console home: the studio's name with a link to its public page, then for staff the day (figures, sessions and
 * new requests), then the newest published posts. The client list has its own page; only a guest, whose few clients
 * are the day's work, has it here, under a section title so the home keeps one page title and one primary action.
 */
function PortfolioHome(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const { role } = standing(session);
  const recheck = useRecheckSession();
  useDocumentTitle(`${m.nav_home()} · ${studio.name}`);
  return (
    <div className="flex flex-col gap-12">
      <HomeTitle studio={studio} />
      {role === "guest" ? undefined : <StaffSections studioSlug={studio.slug} isOwner={role === "owner"} />}
      <RecentPosts studioSlug={studio.slug} />
      {role === "guest" ? <LateClientList studioSlug={studio.slug} onSessionLost={recheck} section /> : undefined}
    </div>
  );
}

/**
 * `/app`. While the server cannot take uploads the home is the client list, its own title and primary
 * action included, as before the portfolio (ruling T26): no posts strip, and no `GET /posts`.
 */
function HomePage(): ReactElement {
  return useUploadsAvailable() ? <PortfolioHome /> : <LateClientsPage />;
}

export { HomePage };
