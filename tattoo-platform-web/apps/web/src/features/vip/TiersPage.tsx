import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import type { MemberRole } from "@/lib/members.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { TierEditor } from "./TierEditor.tsx";

const HEADING_ID = "tiers-title";

/** Who may change the tiers, in the page's first words. */
const LEAD: Readonly<Record<MemberRole, () => string>> = {
  owner: () => m.tiers_lead(),
  artist: () => m.tiers_read_only(),
  assistant: () => m.tiers_read_only(),
  guest: () => m.forbidden_for_guest(),
};

/**
 * `/app/vip/tiers`, for the owner: the tier editor. Anyone else who opens it directly (only the owner's VIP
 * page links here) is told whose it is, and nothing is asked of the API.
 */
function TiersPage(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const { role = "guest" } = standing(session);
  useDocumentTitle(`${m.tiers_title()} · ${studio.name}`);
  return (
    <section aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      {role === "guest" ? undefined : (
        <Link
          to="/app/vip"
          className="inline-flex min-h-11 items-center self-start font-medium text-primary-text underline-offset-4 transition-colors duration-fast ease-out hover:underline"
        >
          {m.tiers_back()}
        </Link>
      )}
      <div className="flex max-w-(--container-prose) flex-col gap-2">
        <h1 id={HEADING_ID} className={CONSOLE_TITLE}>
          {m.tiers_title()}
        </h1>
        <p className="text-base text-muted-foreground">{LEAD[role]()}</p>
      </div>
      {role === "owner" ? <TierEditor studioSlug={studio.slug} /> : undefined}
    </section>
  );
}

export { TiersPage };
