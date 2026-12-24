import type { LucideIcon } from "lucide-react";
import {
  CalendarDaysIcon,
  ChartColumnIcon,
  CrownIcon,
  HouseIcon,
  ImagesIcon,
  InboxIcon,
  ListChecksIcon,
  MegaphoneIcon,
  PlaneIcon,
  StoreIcon,
  TagsIcon,
  UsersIcon,
} from "lucide-react";

import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";

type Destination =
  | "/app"
  | "/app/agenda"
  | "/app/intakes"
  | "/app/portfolio"
  | "/app/clients"
  | "/app/guests"
  | "/app/vip"
  | "/app/campaigns"
  | "/app/insights"
  | "/app/polls"
  | "/app/styles"
  | "/app/studio";

interface NavItem {
  to: Destination;
  label: () => string;
  icon: LucideIcon;
  /** Whether the item is the current page: its own path and the pages under it. */
  current: (pathname: string) => boolean;
}

interface NavGroup {
  id: "everyday" | "grow" | "showcase";
  /** The everyday group leads and needs no name. */
  label?: () => string;
  items: readonly NavItem[];
}

/** One of the paths itself, with or without a trailing slash, or any page under it. */
function under(...paths: readonly string[]): (pathname: string) => boolean {
  return (pathname) => paths.some((path) => pathname === path || pathname.startsWith(`${path}/`));
}

/** The home is `/app` itself (any search), and nothing under it. */
function atHome(pathname: string): boolean {
  return pathname === "/app" || pathname === "/app/";
}

const HOME: NavItem = { to: "/app", label: () => m.nav_home(), icon: HouseIcon, current: atHome };
// The services have no item of their own: the agenda leads to them.
const AGENDA: NavItem = {
  to: "/app/agenda",
  label: () => m.nav_agenda(),
  icon: CalendarDaysIcon,
  current: under("/app/agenda", "/app/services"),
};
/** The one item that carries a count: how many requests are new. */
const INTAKES: NavItem = {
  to: "/app/intakes",
  label: () => m.nav_intakes(),
  icon: InboxIcon,
  current: under("/app/intakes"),
};
const CLIENTS: NavItem = {
  to: "/app/clients",
  label: () => m.nav_clients(),
  icon: UsersIcon,
  current: under("/app/clients"),
};
const MY_CLIENTS: NavItem = { ...CLIENTS, label: () => m.nav_my_clients() };
const VIP: NavItem = { to: "/app/vip", label: () => m.nav_vip(), icon: CrownIcon, current: under("/app/vip") };
const CAMPAIGNS: NavItem = {
  to: "/app/campaigns",
  label: () => m.nav_campaigns(),
  icon: MegaphoneIcon,
  current: under("/app/campaigns"),
};
const INSIGHTS: NavItem = {
  to: "/app/insights",
  label: () => m.nav_insights(),
  icon: ChartColumnIcon,
  current: under("/app/insights"),
};
const POLLS: NavItem = {
  to: "/app/polls",
  label: () => m.nav_polls(),
  icon: ListChecksIcon,
  current: under("/app/polls"),
};
const PORTFOLIO: NavItem = {
  to: "/app/portfolio",
  label: () => m.nav_portfolio(),
  icon: ImagesIcon,
  current: under("/app/portfolio"),
};
const STYLES: NavItem = {
  to: "/app/styles",
  label: () => m.nav_styles(),
  icon: TagsIcon,
  current: under("/app/styles"),
};
const GUESTS: NavItem = {
  to: "/app/guests",
  label: () => m.nav_guests(),
  icon: PlaneIcon,
  current: under("/app/guests"),
};
const STUDIO: NavItem = {
  to: "/app/studio",
  label: () => m.nav_studio(),
  icon: StoreIcon,
  current: under("/app/studio"),
};

/**
 * All staff see the day's work, then what brings clients back, then what the public sees. Owners also run the
 * guest spots and the studio's page. A guest posts during their spot and sees their own clients, and nothing of
 * the agenda, the requests, the ranking, the campaigns, the insights, the polls or the styles. `portfolio` is empty
 * where there is no portfolio to show.
 */
function roleGroups(role: MemberRole, portfolio: readonly NavItem[]): readonly NavGroup[] {
  if (role === "guest") {
    return [{ id: "everyday", items: [HOME, ...portfolio, MY_CLIENTS] }];
  }
  return [
    { id: "everyday", items: [HOME, AGENDA, INTAKES, CLIENTS] },
    { id: "grow", label: () => m.nav_group_grow(), items: [VIP, CAMPAIGNS, INSIGHTS, POLLS] },
    {
      id: "showcase",
      label: () => m.nav_group_showcase(),
      items: role === "owner" ? [...portfolio, STYLES, GUESTS, STUDIO] : [...portfolio, STYLES],
    },
  ];
}

interface Access {
  /** The signed-in user's role at the active studio. */
  role: MemberRole | undefined;
  /** A guest outside their access window: the console shows their spot instead, and there is nowhere to go. */
  gated: boolean;
  /** Whether the server can take uploads (`Me.uploadsAvailable`); without them there is no Portfólio (ruling T26). */
  uploads: boolean;
}

/** The screens this person may open, in groups; none while they may open nothing. */
function navGroups({ role, gated, uploads }: Access): readonly NavGroup[] {
  return gated || role === undefined ? [] : roleGroups(role, uploads ? [PORTFOLIO] : []);
}

export type { NavGroup, NavItem };
export { INTAKES, navGroups };
