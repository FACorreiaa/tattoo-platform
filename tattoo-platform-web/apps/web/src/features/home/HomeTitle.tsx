import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

/** The studio's name, as the home's title, and the way to its public page. */
function HomeTitle({ studio }: { studio: ActiveSession["studio"] }): ReactElement {
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  return (
    <div className="flex flex-col items-start gap-1">
      <h1 className={CONSOLE_TITLE}>{studio.name}</h1>
      <Link
        to="/$slug"
        params={params}
        className="inline-flex min-h-11 items-center font-medium text-primary-text underline underline-offset-4"
      >
        {m.profile_view_page()}
      </Link>
    </div>
  );
}

export { HomeTitle };
