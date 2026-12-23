import type { ReactElement } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";

import { NewSession } from "./NewSession.tsx";
import { PageTitle } from "./PageTitle.tsx";
import { StaffPage } from "./StaffPage.tsx";

const HEADING_ID = "new-session-title";

function renderNew({ me, studio }: ActiveSession): ReactElement {
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      <PageTitle id={HEADING_ID} title={m.session_new()} />
      <NewSession studioSlug={studio.slug} email={me.email} />
    </section>
  );
}

/** `/app/agenda/new`, for staff: books a session, for the lead in `?lead=` when there is one. */
function NewSessionPage(): ReactElement {
  return <StaffPage title={m.session_new()}>{renderNew}</StaffPage>;
}

export { NewSessionPage };
