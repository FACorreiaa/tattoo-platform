import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";

import { newIntakesQuery } from "./intakeQueries.ts";
import { IntakeRow } from "./IntakeRow.tsx";
import { SkeletonRows } from "./IntakeRows.tsx";
import { LoadFailed } from "./LoadFailed.tsx";

/** The home shows the newest few; the inbox has them all. */
const SHOWN = 3;

/** The newest few, or in one line why there are none. */
function Newest({ studioSlug }: { studioSlug: string }): ReactElement {
  const { data, error, refetch } = useQuery(newIntakesQuery(studioSlug));
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  if (data === undefined) {
    return error === null ? <SkeletonRows /> : <LoadFailed error={error} failed={m.inbox_failed} onRetry={retry} />;
  }
  if (data.items.length === 0) {
    return <p className="text-base text-muted-foreground">{m.home_intakes_none()}</p>;
  }
  return (
    <ul className="divide-y divide-border border-y border-border">
      {data.items.slice(0, SHOWN).map((intake) => (
        <IntakeRow key={intake.id} intake={intake} />
      ))}
    </ul>
  );
}

/** The home's newest requests, for staff: the badge's own query, so there is no second request. */
function NewIntakes({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <section aria-labelledby="new-intakes-title" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-x-4">
        <h2 id="new-intakes-title" className="text-xl font-semibold">
          {m.inbox_home_title()}
        </h2>
        <Link
          to="/app/intakes"
          className="inline-flex min-h-11 items-center font-medium text-primary-text underline underline-offset-4"
        >
          {m.inbox_home_all()}
        </Link>
      </div>
      <Newest studioSlug={studioSlug} />
    </section>
  );
}

export { NewIntakes };
