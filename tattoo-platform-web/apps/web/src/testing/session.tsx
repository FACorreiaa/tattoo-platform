// `locale` is `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import type { RouteComponent } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import type { MemberRole } from "@/lib/members.ts";

import type { RenderedRoutes } from "./renderRoutes.tsx";
import { renderRoutes } from "./renderRoutes.tsx";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };

/** Signed in to the demo studio as `role`, with no guest spot, on a server that takes uploads unless told otherwise. */
function sessionAs(role: MemberRole, uploadsAvailable = true): ActiveSession {
  return {
    me: {
      email: "a@b.test",
      locale: null,
      activeTenant: DEMO,
      activeTenantId: "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa",
      memberships: [{ tenant: DEMO, role }],
      uploadsAvailable,
    },
    studio: DEMO,
  };
}

/** `page` inside the console's session context, signed in as `role`. */
function asMember(role: MemberRole, page: RouteComponent): RouteComponent {
  const Page = page;
  return function WithSession(): ReactElement {
    const session = useMemo(() => sessionAs(role), []);
    return (
      <ActiveSessionContext value={session}>
        <Page />
      </ActiveSessionContext>
    );
  };
}

/** Mounts `page` at `address`, a path that can carry a search or a hash, signed in as `role`. Stub fetch first. */
function renderAsMember(role: MemberRole, page: RouteComponent, address: string): RenderedRoutes {
  return renderRoutes({ [address.replace(/[?#].*$/u, "")]: asMember(role, page) }, address);
}

export { asMember, renderAsMember, sessionAs };
