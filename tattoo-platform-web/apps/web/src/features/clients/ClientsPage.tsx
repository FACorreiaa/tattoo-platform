import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { ClientList } from "./ClientList.tsx";

/** `/app/clients`: the client list on its own, as `/app` showed it before the home. */
function ClientsPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.nav_clients()} · ${studio.name}`);
  return <ClientList studioSlug={studio.slug} onSessionLost={useRecheckSession()} />;
}

export { ClientsPage };
