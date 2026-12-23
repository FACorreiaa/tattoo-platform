import type { ReactElement } from "react";

import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { PageTitle } from "./PageTitle.tsx";
import { SessionBadges } from "./SessionBadges.tsx";

interface SessionHeaderProps {
  id: string;
  studioName: string;
  session: Appointment;
}

/** Who the session is for and how it stands, on the page and on the browser's tab. */
function SessionHeader({ id, studioName, session }: SessionHeaderProps): ReactElement {
  const person = personOf(session);
  useDocumentTitle(`${person} · ${studioName}`);
  return (
    <PageTitle id={id} title={person}>
      <SessionBadges session={session} />
    </PageTitle>
  );
}

export { SessionHeader };
