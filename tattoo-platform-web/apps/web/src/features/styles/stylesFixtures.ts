// `locale` is `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import type { MemberRole } from "@/lib/members.ts";

import type { StyleGroup, StyleGroupList } from "./groupsQueries.ts";
import type { Style } from "./stylesQueries.ts";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const IN_STYLE = "70000000-0000-4000-8000-000000000001";
const IN_SUBJECT = "70000000-0000-4000-8000-000000000002";
const IN_PHOTO = "70000000-0000-4000-8000-000000000003";

const FINE: Style = {
  id: "60000000-0000-4000-8000-000000000001",
  name: "Fine line",
  position: 0,
  archived: false,
  groupId: IN_STYLE,
};
const BLACK: Style = {
  id: "60000000-0000-4000-8000-000000000002",
  name: "Blackwork",
  position: 1,
  archived: false,
  groupId: IN_STYLE,
};
const REAL: Style = {
  id: "60000000-0000-4000-8000-000000000003",
  name: "Realismo",
  position: 2,
  archived: false,
  groupId: IN_STYLE,
};
const TRIBAL: Style = {
  id: "60000000-0000-4000-8000-000000000004",
  name: "Tribal",
  position: 3,
  archived: true,
  groupId: IN_STYLE,
};
const ROMAN: Style = {
  id: "60000000-0000-4000-8000-000000000005",
  name: "Romano",
  position: 0,
  archived: false,
  groupId: IN_SUBJECT,
};
const HEALED: Style = {
  id: "60000000-0000-4000-8000-000000000006",
  name: "Cicatrizada",
  position: 0,
  archived: false,
  groupId: IN_PHOTO,
};
const LOOSE: Style = { id: "60000000-0000-4000-8000-000000000007", name: "Sem casa", position: 0, archived: false };
/** As `GET /styles?archived=true` lists them: the active ones in order, then the archived. */
const ALL: Style[] = [FINE, BLACK, REAL, TRIBAL];

const STYLE_GROUP: StyleGroup = {
  id: IN_STYLE,
  name: "Estilo",
  target: "post",
  position: 0,
  archived: false,
  values: [FINE, BLACK, REAL, TRIBAL],
};
const SUBJECT_GROUP: StyleGroup = {
  id: IN_SUBJECT,
  name: "Assunto",
  target: "post",
  position: 1,
  archived: false,
  values: [ROMAN],
};
const PHOTO_GROUP: StyleGroup = {
  id: IN_PHOTO,
  name: "Tipo",
  target: "photo",
  position: 2,
  archived: false,
  values: [HEALED],
};
/** As `GET /style-groups?archived=true` answers for a studio with every value in a group. */
const CATALOGUE: StyleGroupList = { items: [STYLE_GROUP, SUBJECT_GROUP, PHOTO_GROUP], ungrouped: [] };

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

export {
  ALL,
  BLACK,
  CATALOGUE,
  FINE,
  HEALED,
  LOOSE,
  PHOTO_GROUP,
  REAL,
  ROMAN,
  sessionAs,
  STYLE_GROUP,
  SUBJECT_GROUP,
  TRIBAL,
};
