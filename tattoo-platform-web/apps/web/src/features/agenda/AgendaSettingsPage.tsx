import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import type { MemberRole } from "@/lib/members.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { ArtistPanels } from "./ArtistPanels.tsx";
import { OwnerSettings } from "./OwnerSettings.tsx";
import { PageHeader } from "./PageHeader.tsx";
import { PAGE_LINK } from "./pageLink.ts";

const HEADING_ID = "agenda-settings-title";

/** Who may do what, in the page's first words. */
const LEAD: Readonly<Record<MemberRole, () => string>> = {
  owner: () => m.agenda_settings_lead(),
  artist: () => m.agenda_settings_lead_own(),
  assistant: () => m.agenda_settings_read_only(),
  guest: () => m.forbidden_for_guest(),
};

/**
 * `/app/agenda/settings`: each artist's public name, weekly hours and time off, and for the owner online
 * booking and the studio's policies. The owner edits everyone, an artist only themselves, and an assistant reads. A guest who opens it
 * directly is told it is not theirs, and nothing is asked of the API.
 */
function AgendaSettingsPage(): ReactElement {
  const session = useActiveSession();
  const { studio, me } = session;
  const { role = "guest" } = standing(session);
  useDocumentTitle(`${m.agenda_settings_title()} · ${studio.name}`);
  const isStaff = role !== "guest";
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-12">
      <PageHeader id={HEADING_ID} title={m.agenda_settings_title()} lead={LEAD[role]()}>
        {isStaff ? (
          <Link to="/app/services" className={PAGE_LINK}>
            {m.services_title()}
          </Link>
        ) : undefined}
      </PageHeader>
      {isStaff ? <ArtistPanels studioSlug={studio.slug} role={role} email={me.email} /> : undefined}
      {role === "owner" ? <OwnerSettings studioSlug={studio.slug} /> : undefined}
    </section>
  );
}

export { AgendaSettingsPage };
