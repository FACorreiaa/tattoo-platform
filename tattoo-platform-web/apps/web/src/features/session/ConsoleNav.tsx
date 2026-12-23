import { Link, useLocation } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { NewIntakesBadge } from "@/features/intakes/NewIntakesBadge.tsx";
import { ModeSwitcher } from "@/features/theme/ModeSwitcher.tsx";
import { cn } from "@/lib/cn.ts";
import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";

import { SignOutButton } from "./SignOutButton.tsx";

const ITEM = "flex min-h-11 items-center rounded-md px-3 text-base transition-colors duration-fast ease-out";
const ACTIVE = "bg-muted font-semibold text-primary-text";
const INACTIVE = "font-medium text-muted-foreground hover:text-foreground";
// The router marks a link current only on its exact path (any search); `Item.current` adds the pages under it.
const EXACT = { exact: true, includeSearch: false };
const NO_ROUTER_STYLES = {};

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

interface Item {
  to: Destination;
  label: () => string;
  /** Whether the item is the current page: its own path and the pages under it. */
  current: (pathname: string) => boolean;
}

/** One of the paths itself, with or without a trailing slash, or any page under it. */
function under(...paths: readonly string[]): (pathname: string) => boolean {
  return (pathname) => paths.some((path) => pathname === path || pathname.startsWith(`${path}/`));
}

/** The home is `/app` itself (any search), and nothing under it. */
function atHome(pathname: string): boolean {
  return pathname === "/app" || pathname === "/app/";
}

const HOME: Item = { to: "/app", label: () => m.nav_home(), current: atHome };
// The services have no item of their own: the agenda leads to them.
const AGENDA: Item = {
  to: "/app/agenda",
  label: () => m.nav_agenda(),
  current: under("/app/agenda", "/app/services"),
};
const INTAKES: Item = { to: "/app/intakes", label: () => m.nav_intakes(), current: under("/app/intakes") };
const PORTFOLIO: Item = { to: "/app/portfolio", label: () => m.nav_portfolio(), current: under("/app/portfolio") };
const CLIENTS: Item = { to: "/app/clients", label: () => m.nav_clients(), current: under("/app/clients") };
const MY_CLIENTS: Item = { to: "/app/clients", label: () => m.nav_my_clients(), current: under("/app/clients") };
const VIP: Item = { to: "/app/vip", label: () => m.nav_vip(), current: under("/app/vip") };
const CAMPAIGNS: Item = { to: "/app/campaigns", label: () => m.nav_campaigns(), current: under("/app/campaigns") };
const INSIGHTS: Item = { to: "/app/insights", label: () => m.nav_insights(), current: under("/app/insights") };
const POLLS: Item = { to: "/app/polls", label: () => m.nav_polls(), current: under("/app/polls") };
const STYLES: Item = { to: "/app/styles", label: () => m.nav_styles(), current: under("/app/styles") };
const GUESTS: Item = { to: "/app/guests", label: () => m.nav_guests(), current: under("/app/guests") };
const STUDIO: Item = { to: "/app/studio", label: () => m.nav_studio(), current: under("/app/studio") };

/**
 * The home, the agenda, the tattoo requests and the portfolio lead (Task 10, a draft for the owner's verdict). All
 * staff then see the clients, the VIP ranking, the campaigns, the insights, the polls and the styles (the
 * owner's to change, the others' to read, as the screen itself); owners also run the guest spots and the
 * studio's page. A guest posts during their spot and sees their own clients, and nothing of the agenda, the requests,
 * the ranking, the campaigns, the insights, the polls or the styles.
 */
function roleItems(role: MemberRole): readonly Item[] {
  if (role === "owner") {
    return [HOME, AGENDA, INTAKES, PORTFOLIO, CLIENTS, VIP, CAMPAIGNS, INSIGHTS, POLLS, STYLES, GUESTS, STUDIO];
  }
  return role === "guest"
    ? [HOME, PORTFOLIO, MY_CLIENTS]
    : [HOME, AGENDA, INTAKES, PORTFOLIO, CLIENTS, VIP, CAMPAIGNS, INSIGHTS, POLLS, STYLES];
}

/** The role's items; without uploads there is no portfolio to lead with, so it is left out (ruling T26). */
function itemsFor(role: MemberRole | undefined, gated: boolean, uploads: boolean): readonly Item[] {
  if (gated || role === undefined) {
    return [];
  }
  const items = roleItems(role);
  return uploads ? items : items.filter((item) => item !== PORTFOLIO);
}

interface ConsoleNavProps {
  /** The active studio, whose new requests the badge counts. */
  studioSlug: string;
  /** The signed-in user's role at the active studio. */
  role: MemberRole | undefined;
  /** A guest outside their access window: the console shows their spot instead, and there is nowhere to go. */
  gated: boolean;
  /** Whether the server can take uploads (`Me.uploadsAvailable`); without them there is no Portfólio. */
  uploads: boolean;
}

/**
 * The items the role may open. The current one has an `primary-text` label at weight 600 on
 * `muted`, and `aria-current="page"`, on its own path and on the pages under it.
 */
function ConsoleNav({ studioSlug, role, gated, uploads }: ConsoleNavProps): ReactElement {
  const pathname = useLocation({ select: (location) => location.pathname });
  return (
    <ul className="flex flex-col gap-1">
      {itemsFor(role, gated, uploads).map((item) => {
        const current = item.current(pathname);
        return (
          <li key={item.to}>
            <Link
              to={item.to}
              aria-current={current ? "page" : undefined}
              activeOptions={EXACT}
              activeProps={NO_ROUTER_STYLES}
              className={cn(ITEM, current ? ACTIVE : INACTIVE)}
            >
              {item.label()}
              {item === INTAKES ? <NewIntakesBadge studioSlug={studioSlug} /> : undefined}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

/** Below the navigation: the language and appearance pickers, then sign-out. */
function ConsoleUtilities(): ReactElement {
  return (
    <>
      <LocaleSwitcher />
      <ModeSwitcher />
      <SignOutButton className="w-full" />
    </>
  );
}

export type { ConsoleNavProps };
export { ConsoleNav, ConsoleUtilities };
