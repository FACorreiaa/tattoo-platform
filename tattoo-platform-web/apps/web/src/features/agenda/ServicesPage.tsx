import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { PageHeader } from "./PageHeader.tsx";
import { PAGE_LINK } from "./pageLink.ts";
import { ServiceList } from "./ServiceList.tsx";
import { SERVICES_HEADING_ID } from "./useOpenService.ts";

/**
 * `/app/services`: what the studio sells. The owner adds, edits and archives; artists and assistants read the same
 * list. A guest who opens it directly is told it is not theirs, and nothing is asked of the API.
 */
function ServicesPage(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const { role } = standing(session);
  useDocumentTitle(`${m.services_title()} · ${studio.name}`);
  const isStaff = role !== undefined && role !== "guest";
  if (!isStaff) {
    return (
      <section aria-labelledby={SERVICES_HEADING_ID}>
        <PageHeader id={SERVICES_HEADING_ID} title={m.services_title()} lead={m.forbidden_for_guest()} />
      </section>
    );
  }
  const isOwner = role === "owner";
  return (
    <section aria-labelledby={SERVICES_HEADING_ID} className="flex flex-col gap-8">
      <PageHeader
        id={SERVICES_HEADING_ID}
        title={m.services_title()}
        lead={isOwner ? m.services_lead() : m.services_read_only()}
      >
        <Link to="/app/agenda/settings" className={PAGE_LINK}>
          {m.agenda_settings_title()}
        </Link>
      </PageHeader>
      <ServiceList studioSlug={studio.slug} canEdit={isOwner} />
    </section>
  );
}

export { ServicesPage };
