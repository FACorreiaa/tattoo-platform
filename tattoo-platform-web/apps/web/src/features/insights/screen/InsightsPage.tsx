import type { ReactElement } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { InsightsOverview } from "./InsightsOverview.tsx";
import { RequestsSection } from "./RequestsSection.tsx";

/**
 * `/app/insights`, for staff: what became of the tattoo requests, then clients by status over the last twelve months, who is fading (with a
 * personal link to send them), the most and the least engaged, and the styles and posts people look at.
 * The statuses are worked out nightly, and the screen says so when the last night's are missing. A guest who opens it directly (the nav
 * never offers it) is told it is not theirs, and nothing is asked of the API.
 */
function InsightsPage(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const { role } = standing(session);
  useDocumentTitle(`${m.insights_title()} · ${studio.name}`);
  const isStaff = role !== undefined && role !== "guest";
  return (
    <section aria-labelledby="insights-title" className="flex flex-col gap-8">
      <div className="flex max-w-(--container-prose) flex-col gap-2">
        <h1 id="insights-title" className={CONSOLE_TITLE}>
          {m.insights_title()}
        </h1>
        {isStaff ? undefined : <p className="text-base text-muted-foreground">{m.forbidden_for_guest()}</p>}
      </div>
      {isStaff ? (
        <>
          <RequestsSection studioSlug={studio.slug} />
          <InsightsOverview studioSlug={studio.slug} canOpenPosts={session.me.uploadsAvailable} />
        </>
      ) : undefined}
    </section>
  );
}

export { InsightsPage };
