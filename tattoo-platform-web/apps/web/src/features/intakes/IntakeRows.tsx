import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { useIsGuest } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import type { IntakeCounts, IntakeSummary } from "./intakeQueries.ts";
import { IntakeRow } from "./IntakeRow.tsx";

const LINE = "max-w-(--container-prose) text-base text-muted-foreground";
const SKELETON_WIDTHS = ["w-40", "w-56", "w-48", "w-36", "w-52"] as const;

/** Rows on their way, shaped as the real ones. */
function SkeletonRows(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-border border-y border-border">
        {SKELETON_WIDTHS.map((width) => (
          <li key={width} className="flex items-center gap-4 py-3">
            <span className="size-14 shrink-0 rounded-sm bg-muted motion-safe:animate-pulse" />
            <span className="flex min-w-0 flex-col gap-2">
              <span className={`h-4 max-w-full rounded-sm bg-muted motion-safe:animate-pulse ${width}`} />
              <span className="h-3 w-32 rounded-sm bg-muted motion-safe:animate-pulse" />
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** No request at all: what will come, and, to staff, the form that brings it, which is the studio's. */
function NoIntakes({ studioSlug }: { studioSlug: string }): ReactElement {
  const isGuest = useIsGuest();
  const params = useMemo(() => ({ slug: studioSlug }), [studioSlug]);
  return (
    <div className="flex flex-col items-start gap-4">
      <p className={LINE}>{m.inbox_empty()}</p>
      {isGuest ? undefined : (
        <Link to="/$slug/intake" params={params} className={linkButtonStyles("primary")}>
          {m.inbox_form_link()}
        </Link>
      )}
    </div>
  );
}

interface IntakeRowsProps {
  studioSlug: string;
  items: readonly IntakeSummary[];
  counts: IntakeCounts | undefined;
  focusId?: string | undefined;
}

/** The requests as rows; none, and there are others: one line; none of any status: where they come from. */
function IntakeRows({ studioSlug, items, counts, focusId }: IntakeRowsProps): ReactElement {
  if (items.length === 0) {
    const others = Object.values(counts ?? {}).some((count) => count > 0);
    return others ? <p className={LINE}>{m.inbox_empty_filter()}</p> : <NoIntakes studioSlug={studioSlug} />;
  }
  return (
    <ul className="divide-y divide-border border-y border-border">
      {items.map((intake) => (
        <IntakeRow key={intake.id} intake={intake} takesFocus={intake.id === focusId} />
      ))}
    </ul>
  );
}

export { IntakeRows, SkeletonRows };
