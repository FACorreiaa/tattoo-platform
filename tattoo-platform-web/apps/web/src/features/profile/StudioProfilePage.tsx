import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { IntakeRulesForm } from "@/features/intakes/IntakeRulesForm.tsx";
import { InstagramCard } from "@/features/integrations/InstagramCard.tsx";
import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { ProfileLoader } from "./ProfileLoader.tsx";

/** Someone other than the owner who opened `/app/studio` directly: the page is the owner's. */
function OwnerOnly(): ReactElement {
  return (
    <section aria-labelledby="profile-title" className="flex max-w-(--container-prose) flex-col gap-4">
      <h1 id="profile-title" className={CONSOLE_TITLE}>
        {m.profile_owner_only_title()}
      </h1>
      <p className="text-base text-muted-foreground">{m.profile_owner_only_body()}</p>
    </section>
  );
}

/**
 * `/app/studio`, the owner's: the public page's profile, with a link to see the page, the rules of
 * its tattoo requests, and its Instagram. Anyone else gets a page that says it is the owner's, and nothing is asked of the API.
 */
function StudioProfilePage(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const isOwner = standing(session).role === "owner";
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  useDocumentTitle(`${isOwner ? m.profile_title() : m.profile_owner_only_title()} · ${studio.name}`);
  if (!isOwner) {
    return <OwnerOnly />;
  }
  return (
    <section aria-labelledby="profile-title" className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 id="profile-title" className={CONSOLE_TITLE}>
          {m.profile_title()}
        </h1>
        <Link
          to="/$slug"
          params={params}
          className="inline-flex min-h-11 items-center font-medium text-primary-text underline underline-offset-4"
        >
          {m.profile_view_page()}
        </Link>
      </div>
      <ProfileLoader studioSlug={studio.slug} />
      <IntakeRulesForm studioSlug={studio.slug} />
      <InstagramCard studioSlug={studio.slug} />
    </section>
  );
}

export { StudioProfilePage };
