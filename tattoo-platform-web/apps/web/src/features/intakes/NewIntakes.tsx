import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { newIntakesQuery } from "./intakeQueries.ts";
import { IntakeRow } from "./IntakeRow.tsx";

/** The home shows the newest few; the inbox has them all. */
const SHOWN = 3;

/**
 * The home's newest requests, for staff: the badge's own query, so there is no second request. Nothing new, or no
 * answer: nothing at all, since the home is not about them.
 */
function NewIntakes({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const { data } = useQuery(newIntakesQuery(studioSlug));
  if (data === undefined || data.items.length === 0) {
    return undefined;
  }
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
      <ul className="divide-y divide-border border-y border-border">
        {data.items.slice(0, SHOWN).map((intake) => (
          <IntakeRow key={intake.id} intake={intake} />
        ))}
      </ul>
    </section>
  );
}

export { NewIntakes };
