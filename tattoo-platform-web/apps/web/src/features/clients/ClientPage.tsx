import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { ClientDetail } from "./ClientDetail.tsx";
import { clientQuery } from "./clientQueries.ts";

/** `/app/clients/$clientId`: one client. The role decides whether the artists can be changed here. */
function ClientPage({ clientId }: { clientId: string }): ReactElement {
  const { me, studio } = useActiveSession();
  const role = me.memberships.find(({ tenant }) => tenant.slug === studio.slug)?.role;
  const client = useQuery(clientQuery(studio.slug, clientId));
  useDocumentTitle(`${client.data?.name ?? m.nav_clients()} · ${studio.name}`);
  return <ClientDetail studioSlug={studio.slug} clientId={clientId} role={role} onSessionLost={useRecheckSession()} />;
}

export { ClientPage };
