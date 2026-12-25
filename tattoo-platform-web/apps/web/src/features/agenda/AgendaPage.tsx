import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { CalendarBanner } from "@/features/integrations/CalendarBanner.tsx";
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { PAGE_LINK } from "./pageLink.ts";
import { StaffPage } from "./StaffPage.tsx";
import { Week } from "./Week.tsx";

const HEADING_ID = "agenda-title";

function renderWeek({ studio }: ActiveSession): ReactElement {
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h1 id={HEADING_ID} tabIndex={-1} className={CONSOLE_TITLE}>
            {m.nav_agenda()}
          </h1>
          <Link to="/app/agenda/new" className={linkButtonStyles("primary")}>
            {m.session_new()}
          </Link>
        </div>
        <div className="flex flex-wrap gap-x-6">
          <Link to="/app/services" className={PAGE_LINK}>
            {m.services_title()}
          </Link>
          <Link to="/app/agenda/settings" className={PAGE_LINK}>
            {m.agenda_settings_title()}
          </Link>
        </div>
      </div>
      <CalendarBanner studioSlug={studio.slug} />
      <Week key={studio.slug} studioSlug={studio.slug} />
    </section>
  );
}

/** `/app/agenda`, for staff: a week of the studio, day by day, after what still waits for an answer, a reminder or an outcome. */
function AgendaPage(): ReactElement {
  return <StaffPage title={m.nav_agenda()}>{renderWeek}</StaffPage>;
}

export { AgendaPage };
