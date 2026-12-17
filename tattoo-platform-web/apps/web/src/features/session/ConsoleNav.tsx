import { Link, useLocation } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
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

type Destination = "/app" | "/app/guests" | "/app/vip" | "/app/campaigns";

interface Item {
  to: Destination;
  label: () => string;
  /** Whether the item is the current page: its own path and the pages under it. */
  current: (pathname: string) => boolean;
}

/** The client list is `/app` itself (any search); a client's pages sit under `/app/clients`. */
function inClients(pathname: string): boolean {
  return pathname === "/app" || pathname === "/app/" || pathname.startsWith("/app/clients/");
}

function inGuests(pathname: string): boolean {
  return pathname === "/app/guests" || pathname.startsWith("/app/guests/");
}

function inVip(pathname: string): boolean {
  return pathname === "/app/vip" || pathname.startsWith("/app/vip/");
}

function inCampaigns(pathname: string): boolean {
  return pathname === "/app/campaigns" || pathname.startsWith("/app/campaigns/");
}

const CLIENTS: Item = { to: "/app", label: () => m.nav_clients(), current: inClients };
const MY_CLIENTS: Item = { to: "/app", label: () => m.nav_my_clients(), current: inClients };
const GUESTS: Item = { to: "/app/guests", label: () => m.nav_guests(), current: inGuests };
const VIP: Item = { to: "/app/vip", label: () => m.nav_vip(), current: inVip };
const CAMPAIGNS: Item = { to: "/app/campaigns", label: () => m.nav_campaigns(), current: inCampaigns };

/**
 * Owners run the studio's guest spots; all staff see the clients, the VIP ranking and the campaigns; a
 * guest sees their own clients and nothing of the ranking or the campaigns.
 */
function itemsFor(role: MemberRole | undefined, gated: boolean): readonly Item[] {
  if (gated || role === undefined) {
    return [];
  }
  if (role === "owner") {
    return [CLIENTS, VIP, CAMPAIGNS, GUESTS];
  }
  return role === "guest" ? [MY_CLIENTS] : [CLIENTS, VIP, CAMPAIGNS];
}

interface ConsoleNavProps {
  /** The signed-in user's role at the active studio. */
  role: MemberRole | undefined;
  /** A guest outside their access window: the console shows their spot instead, and there is nowhere to go. */
  gated: boolean;
}

/**
 * The items the role may open. The current one has an `primary-text` label at weight 600 on
 * `muted`, and `aria-current="page"`, on its own path and on the pages under it.
 */
function ConsoleNav({ role, gated }: ConsoleNavProps): ReactElement {
  const pathname = useLocation({ select: (location) => location.pathname });
  return (
    <ul className="flex flex-col gap-1">
      {itemsFor(role, gated).map((item) => {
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
