import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { CalendarBanner } from "@/features/integrations/CalendarBanner.tsx";
import { useActiveSession, useIsGuest } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { PAGE_LINK } from "./pageLink.ts";
import { Week } from "./Week.tsx";

const HEADING_ID = "agenda-title";

/** The pages behind the agenda. */
function StaffLinks(): ReactElement {
  return (
    <div className="flex flex-wrap gap-x-6">
      <Link to="/app/services" className={PAGE_LINK}>
        {m.services_title()}
      </Link>
      <Link to="/app/agenda/settings" className={PAGE_LINK}>
        {m.agenda_settings_title()}
      </Link>
    </div>
  );
}

/**
 * `/app/agenda`: a week of the studio, day by day, after what still waits for an answer, a reminder or an outcome.
 * A guest has their own sessions, and when the others are busy.
 */
function AgendaPage(): ReactElement {
  const { studio } = useActiveSession();
  const isGuest = useIsGuest();
  useDocumentTitle(`${m.nav_agenda()} · ${studio.name}`);
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h1 id={HEADING_ID} tabIndex={-1} className={CONSOLE_TITLE}>
            {m.nav_agenda()}
          </h1>
          {isGuest ? undefined : (
            <Link to="/app/agenda/new" className={linkButtonStyles("primary")}>
              {m.session_new()}
            </Link>
          )}
        </div>
        {isGuest ? undefined : <StaffLinks />}
      </div>
      {isGuest ? undefined : <CalendarBanner studioSlug={studio.slug} />}
      <Week key={studio.slug} studioSlug={studio.slug} />
    </section>
  );
}

export { AgendaPage };
