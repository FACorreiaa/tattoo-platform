import type { ReactElement, ReactNode } from "react";
import { useMemo } from "react";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import type { MemberRole } from "@/lib/members.ts";
import { sessionAs } from "@/testing/session.tsx";

import { IntakePage } from "./IntakePage.tsx";
import { LEAD_ID } from "./intakesFixtures.ts";
import { IntakesPage } from "./IntakesPage.tsx";

/** The console's session around a page, signed in to the demo studio as `as`. */
function AsMember({ as, children }: { as: MemberRole; children: ReactNode }): ReactElement {
  const session = useMemo(() => sessionAs(as), [as]);
  return <ActiveSessionContext value={session}>{children}</ActiveSessionContext>;
}

function OwnerInbox(): ReactElement {
  return (
    <AsMember as="owner">
      <IntakesPage />
    </AsMember>
  );
}

function OwnerCard(): ReactElement {
  return (
    <AsMember as="owner">
      <IntakePage intakeId={LEAD_ID} />
    </AsMember>
  );
}

function GuestInbox(): ReactElement {
  return (
    <AsMember as="guest">
      <IntakesPage />
    </AsMember>
  );
}

function GuestCard(): ReactElement {
  return (
    <AsMember as="guest">
      <IntakePage intakeId={LEAD_ID} />
    </AsMember>
  );
}

export { GuestCard, GuestInbox, OwnerCard, OwnerInbox };
