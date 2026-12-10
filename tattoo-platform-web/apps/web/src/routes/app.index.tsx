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

/** `?q=` is the list's search text. Inline and dependency-free: this part of the route ships with every page. */
interface ClientSearch {
  // oxlint-disable-next-line eslint/id-length -- the address's own parameter: /app?q=ana
  q?: string;
}

/** The router reads `?q=123` as a number; it is still search text. */
function validateSearch(search: Record<string, unknown>): ClientSearch {
  const raw = search["q"];
  const text = typeof raw === "number" ? String(raw) : raw;
  // oxlint-disable-next-line eslint/id-length -- as above
  return typeof text === "string" && text !== "" ? { q: text } : {};
}

export const Route = createFileRoute("/app/")({ validateSearch, component: ClientsPage });
