import { createFileRoute, Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { Shell } from "@/ui/Shell.tsx";

// Router appends these to `className`; kept apart so two text colours never compete for the same item.
const ACTIVE = { className: "bg-surface-raised font-semibold text-accent-text" };
const INACTIVE = { className: "font-medium text-fg-muted hover:text-fg" };

/** The active item: `accent-text` at weight 600 on `surface-raised`, and `aria-current="page"`. */
function PlaceholderNav(): ReactElement {
  return (
    <ul className="flex items-center gap-2 lg:flex-col lg:items-stretch">
      <li>
        <Link
          to="/"
          className="inline-flex min-h-11 items-center rounded-md px-3 text-base transition-colors duration-fast ease-out"
          activeProps={ACTIVE}
          inactiveProps={INACTIVE}
        >
          {m.shell_nav_home()}
        </Link>
      </li>
      <li className="ml-auto lg:mt-4 lg:ml-0">
        <LocaleSwitcher />
      </li>
    </ul>
  );
}

const NAV = <PlaceholderNav />;

/** Placeholder until Task 12 builds the real routes: the shell, the display face and the tier badges. */
function Index(): ReactElement {
  return (
    <Shell nav={NAV}>
      <div className="flex max-w-(--container-prose) flex-col gap-6">
        <h1 className="font-display text-4xl font-normal tracking-display md:text-5xl">{m.app_name()}</h1>
        <p className="text-lg text-fg-muted">{m.index_intro()}</p>
        <ul className="flex flex-wrap gap-2">
          <li>
            <Badge tier="bronze" />
          </li>
          <li>
            <Badge tier="silver" />
          </li>
          <li>
            <Badge tier="gold" />
          </li>
          <li>
            <Badge tier="black" />
          </li>
        </ul>
      </div>
    </Shell>
  );
}

export const Route = createFileRoute("/")({ component: Index });
