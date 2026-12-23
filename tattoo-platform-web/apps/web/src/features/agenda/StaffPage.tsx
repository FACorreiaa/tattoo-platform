import type { ReactElement, ReactNode } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { PageHeader } from "./PageHeader.tsx";

interface StaffPageProps {
  title: string;
  /** The page, for staff. */
  children: (session: ActiveSession) => ReactNode;
}

/** The agenda is staff only: a guest who opens a page of it by its address is told so, and nothing is asked of the API. */
function StaffPage({ title, children }: StaffPageProps): ReactElement {
  const session = useActiveSession();
  const { role = "guest" } = standing(session);
  useDocumentTitle(`${title} · ${session.studio.name}`);
  return role === "guest" ? (
    <section aria-labelledby="staff-only-title">
      <PageHeader id="staff-only-title" title={title} lead={m.forbidden_for_guest()} />
    </section>
  ) : (
    <>{children(session)}</>
  );
}

export { StaffPage };
