import { Link } from "@tanstack/react-router";
import type { ComponentProps, ReactElement } from "react";

import { NewIntakesBadge } from "@/features/intakes/NewIntakesBadge.tsx";

import type { NavItem } from "./navItems.ts";
import { INTAKES } from "./navItems.ts";
import type { NavShape } from "./navStyles.ts";
import { navStyles, usePathname } from "./navStyles.ts";

// The router marks a link current only on its exact path (any search); `NavItem.current` adds the pages under it.
const EXACT = { exact: true, includeSearch: false };
const NO_ROUTER_STYLES = {};

interface NavLinkProps extends Pick<ComponentProps<"a">, "onClick"> {
  item: NavItem;
  shape: NavShape;
  /** The active studio, whose new requests the badge counts. */
  studioSlug: string;
}

/**
 * One screen of the console. The current one has a `primary-text` label at weight 600 on `muted`, and
 * `aria-current="page"`, on its own path and on the pages under it.
 */
function NavLink({ item, shape, studioSlug, onClick }: NavLinkProps): ReactElement {
  const current = item.current(usePathname());
  const Icon = item.icon;
  return (
    <Link
      to={item.to}
      aria-current={current ? "page" : undefined}
      activeOptions={EXACT}
      activeProps={NO_ROUTER_STYLES}
      className={navStyles(shape, current)}
      onClick={onClick}
    >
      <Icon aria-hidden="true" strokeWidth={1.5} className="size-5 shrink-0" />
      <span className="min-w-0">{item.label()}</span>
      {item === INTAKES ? <NewIntakesBadge studioSlug={studioSlug} corner={shape === "tab"} /> : undefined}
    </Link>
  );
}

export { NavLink };
