import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { m } from "@/paraglide/messages.js";

import { SignOutButton } from "./SignOutButton.tsx";

// The router appends these to `className`; kept apart so two text colours never compete on one item.
const ACTIVE = { className: "bg-surface-raised font-semibold text-accent-text" };
const INACTIVE = { className: "font-medium text-fg-muted hover:text-fg" };
// Exact path, any search: `/app?q=ana` is still the client list.
const EXACT = { exact: true, includeSearch: false };

/** The active item: `accent-text` at weight 600 on `surface-raised`, with `aria-current="page"`. */
function ConsoleNav(): ReactElement {
  return (
    <ul className="flex flex-col gap-1">
      <li>
        <Link
          to="/app"
          activeOptions={EXACT}
          className="flex min-h-11 items-center rounded-md px-3 text-base transition-colors duration-fast ease-out"
          activeProps={ACTIVE}
          inactiveProps={INACTIVE}
        >
          {m.nav_clients()}
        </Link>
      </li>
    </ul>
  );
}

/** Below the navigation: the locale switcher, then sign-out. */
function ConsoleUtilities(): ReactElement {
  return (
    <>
      <LocaleSwitcher />
      <SignOutButton className="w-full" />
    </>
  );
}

export { ConsoleNav, ConsoleUtilities };
