import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ChevronRightIcon } from "lucide-react";
import type { ReactElement } from "react";

import { postsQuery } from "@/features/portfolio/portfolioQueries.ts";
import { profileQuery } from "@/features/profile/profileQueries.ts";
import { m } from "@/paraglide/messages.js";

import { setupQuery, setupSteps } from "./setupSteps.ts";

/**
 * What is left before a new studio's page is ready, for its owner, each step with the way to it. Nothing until every
 * answer is here, nothing if one does not come, and nothing once all is done: it never flashes on an owner's home.
 */
function SetupChecklist({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const profile = useQuery(profileQuery(studioSlug));
  const posts = useQuery(postsQuery(studioSlug));
  const facts = useQuery(setupQuery(studioSlug));
  if (profile.data === undefined || posts.data === undefined || facts.data === undefined) {
    return undefined;
  }
  const steps = setupSteps(profile.data, posts.data, facts.data);
  const left = steps.filter(({ isDone }) => !isDone);
  if (left.length === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby="setup-title" className="flex flex-col gap-2 rounded-lg bg-card p-4 sm:p-6">
      <h2 id="setup-title" className="text-xl font-semibold">
        {m.setup_title()}
      </h2>
      <p className="text-base text-muted-foreground">
        {m.setup_progress({ done: String(steps.length - left.length), total: String(steps.length) })}
      </p>
      <ul className="divide-y divide-border">
        {left.map(({ key, label, to }) => (
          <li key={key}>
            <Link
              to={to}
              className="flex min-h-14 items-center justify-between gap-4 text-base font-medium transition-colors duration-fast ease-out hover:text-primary-text"
            >
              <span className="min-w-0">{label}</span>
              <ChevronRightIcon
                aria-hidden="true"
                strokeWidth={1.5}
                className="size-5 shrink-0 text-muted-foreground"
              />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

export { SetupChecklist };
