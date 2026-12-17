import type { ReactElement } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { GuestSpots } from "./GuestSpots.tsx";
import { GuestWindowSettings } from "./GuestWindowSettings.tsx";
import { InviteGuestForm } from "./InviteGuestForm.tsx";

const SECTION_TITLE = "text-xl font-semibold";

/** Someone other than the owner who opened `/app/guests` directly: the nav never offers it to them. */
function OwnerOnly(): ReactElement {
  return (
    <section aria-labelledby="guests-title" className="flex max-w-(--container-prose) flex-col gap-4">
      <h1 id="guests-title" className={CONSOLE_TITLE}>
        {m.guests_owner_only_title()}
      </h1>
      <p className="text-base text-muted-foreground">{m.guests_owner_only_body()}</p>
    </section>
  );
}

/**
 * `/app/guests`, the owner's: the spots grouped by where they stand, the invitation form, and the
 * access window. Anyone else gets a page that says it is the owner's, and nothing is asked of the API.
 */
function GuestsPage(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const { role } = standing(session);
  const recheck = useRecheckSession();
  useDocumentTitle(`${role === "owner" ? m.guests_title() : m.guests_owner_only_title()} · ${studio.name}`);
  if (role !== "owner") {
    return <OwnerOnly />;
  }
  return (
    <div className="flex flex-col gap-16">
      <section aria-labelledby="guests-title" className="flex flex-col gap-8">
        <h1 id="guests-title" className={CONSOLE_TITLE}>
          {m.guests_title()}
        </h1>
        <GuestSpots studioSlug={studio.slug} onSessionLost={recheck} />
      </section>
      <section aria-labelledby="invite-title" className="flex flex-col gap-6">
        <h2 id="invite-title" className={SECTION_TITLE}>
          {m.invite_title()}
        </h2>
        <InviteGuestForm studioSlug={studio.slug} />
      </section>
      <section aria-labelledby="window-title" className="flex flex-col gap-6">
        <div className="flex max-w-(--container-prose) flex-col gap-2">
          <h2 id="window-title" className={SECTION_TITLE}>
            {m.window_title()}
          </h2>
          <p className="text-base text-muted-foreground">{m.window_lead()}</p>
        </div>
        <GuestWindowSettings studioSlug={studio.slug} />
      </section>
    </div>
  );
}

export { GuestsPage };
