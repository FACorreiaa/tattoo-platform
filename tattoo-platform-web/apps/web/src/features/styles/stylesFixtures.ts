// `locale` is `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import type { MemberRole } from "@/lib/members.ts";

import type { Style } from "./stylesQueries.ts";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const FINE: Style = { id: "60000000-0000-4000-8000-000000000001", name: "Fine line", position: 0, archived: false };
const BLACK: Style = { id: "60000000-0000-4000-8000-000000000002", name: "Blackwork", position: 1, archived: false };
const REAL: Style = { id: "60000000-0000-4000-8000-000000000003", name: "Realismo", position: 2, archived: false };
const TRIBAL: Style = { id: "60000000-0000-4000-8000-000000000004", name: "Tribal", position: 3, archived: true };
/** As `GET /styles?archived=true` lists them: the active ones in order, then the archived. */
const ALL: Style[] = [FINE, BLACK, REAL, TRIBAL];

/** A session at the demo studio in `role`, for a page that reads `useActiveSession`. */
function sessionAs(role: MemberRole): ActiveSession {
  return {
    me: {
      email: "a@b.test",
      locale: null,
      activeTenant: DEMO,
      activeTenantId: "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa",
      memberships: [{ tenant: DEMO, role }],
      uploadsAvailable: true,
    },
    studio: DEMO,
  };
}

export { ALL, BLACK, FINE, REAL, sessionAs, TRIBAL };
