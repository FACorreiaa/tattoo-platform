import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { PAGE_LINK } from "./pageLink.ts";
import { StaffPage } from "./StaffPage.tsx";
import { Week } from "./Week.tsx";

const HEADING_ID = "agenda-title";

function renderWeek({ studio }: ActiveSession): ReactElement {
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      <div className="flex flex-col gap-2">
        <h1 id={HEADING_ID} className={CONSOLE_TITLE}>
          {m.nav_agenda()}
        </h1>
        <div className="flex flex-wrap gap-x-6">
          <Link to="/app/services" className={PAGE_LINK}>
            {m.services_title()}
          </Link>
          <Link to="/app/agenda/settings" className={PAGE_LINK}>
            {m.agenda_settings_title()}
          </Link>
        </div>
      </div>
      <Week studioSlug={studio.slug} />
    </section>
  );
}

/** `/app/agenda`, for staff: a week of the studio, day by day, after what still waits for an outcome. */
function AgendaPage(): ReactElement {
  return <StaffPage title={m.nav_agenda()}>{renderWeek}</StaffPage>;
}

export { AgendaPage };
