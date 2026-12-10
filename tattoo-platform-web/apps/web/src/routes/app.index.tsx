import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { ClientList } from "@/features/clients/ClientList.tsx";
import { useActiveSession } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

function ClientsPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.nav_clients()} · ${studio.name}`);
  return <ClientList studioSlug={studio.slug} onSessionLost={useRecheckSession()} />;
}

export const Route = createFileRoute("/app/")({ component: ClientsPage });
