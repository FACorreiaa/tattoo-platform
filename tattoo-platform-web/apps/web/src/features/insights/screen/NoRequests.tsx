import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

/** A studio nobody has asked yet: what will come, and the form that brings it. */
function NoRequests({ studioSlug }: { studioSlug: string }): ReactElement {
  const params = useMemo(() => ({ slug: studioSlug }), [studioSlug]);
  return (
    <div className="flex flex-col items-start gap-4">
      <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.insights_requests_empty()}</p>
      <Link to="/$slug/intake" params={params} className={linkButtonStyles("secondary")}>
        {m.inbox_form_link()}
      </Link>
    </div>
  );
}

export { NoRequests };
