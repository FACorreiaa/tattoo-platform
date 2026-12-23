import type { ReactElement, ReactNode } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

interface IntakeGateProps {
  /** The page, for staff, given the active studio. */
  children: (studio: ActiveSession["studio"]) => ReactNode;
}

/**
 * Requests are staff only, as campaigns are: a guest who opens one by its address is told that it is not
 * theirs, in the words of the API's `forbidden_for_guest`, and nothing is asked of the API.
 */
function IntakeGate({ children }: IntakeGateProps): ReactElement {
  const session = useActiveSession();
  if (standing(session).role === "guest") {
    return (
      <section aria-labelledby="intakes-title" className="flex flex-col gap-8">
        <h1 id="intakes-title" className={CONSOLE_TITLE}>
          {m.nav_intakes()}
        </h1>
        <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.forbidden_for_guest()}</p>
      </section>
    );
  }
  return <>{children(session.studio)}</>;
}

export type { IntakeGateProps };
export { IntakeGate };
