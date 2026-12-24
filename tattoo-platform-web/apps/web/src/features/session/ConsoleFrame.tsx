import type { ReactElement, ReactNode } from "react";
import { useMemo } from "react";

import { Shell } from "@/ui/Shell.tsx";

import { AccountMenu } from "./AccountMenu.tsx";
import { standing } from "./activeSession.ts";
import { ConsoleNav } from "./ConsoleNav.tsx";
import { ConsoleTabs } from "./ConsoleTabs.tsx";
import { navGroups } from "./navItems.ts";
import type { ActiveSession } from "./RequireSession.tsx";
import { StudioBrand } from "./StudioBrand.tsx";

/** The Shell filled in for this person: their studio, the screens they may open, and their account. */
function ConsoleFrame({ session, children }: { session: ActiveSession; children: ReactNode }): ReactElement {
  const { role, gated } = standing(session);
  const { email, uploadsAvailable: uploads } = session.me;
  const { slug } = session.studio;
  const brand = useMemo(() => <StudioBrand session={session} />, [session]);
  const groups = useMemo(() => navGroups({ role, gated, uploads }), [role, gated, uploads]);
  const nav = useMemo(
    () => (groups.length === 0 ? undefined : <ConsoleNav studioSlug={slug} groups={groups} />),
    [slug, groups],
  );
  const tabs = useMemo(
    () => (groups.length === 0 ? undefined : <ConsoleTabs studioSlug={slug} groups={groups} />),
    [slug, groups],
  );
  const account = useMemo(() => <AccountMenu email={email} />, [email]);
  return (
    <Shell brand={brand} nav={nav} tabs={tabs} account={account}>
      {children}
    </Shell>
  );
}

export { ConsoleFrame };
