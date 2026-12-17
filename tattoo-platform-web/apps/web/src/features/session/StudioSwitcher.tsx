import type { ReactElement } from "react";
import { useCallback, useId } from "react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.tsx";
import { formatSpotDates, roleLabel } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { ActiveSession } from "./RequireSession.tsx";
import { useChooseStudio } from "./useChooseStudio.ts";
import type { Me, Studio } from "./useMe.ts";

type Membership = Me["memberships"][number];

/** The role at a studio; for a guest with a spot there, its days ("Convidado, 7–14 de dezembro"). */
function describe({ role, guestSpot }: Membership): string {
  return guestSpot === undefined ? roleLabel(role) : m.member_guest_spot({ dates: formatSpotDates(guestSpot) });
}

/** 20 px, 1.5 px stroke, `currentColor`. */
function Chevron(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0 text-muted-foreground"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="m5.5 7.75 4.5 4.5 4.5-4.5" />
    </svg>
  );
}

function StudioItem({ membership, isActive }: { membership: Membership; isActive: boolean }): ReactElement {
  const { tenant } = membership;
  const detail = useId();
  // Named by the studio alone, described by the role, as screen readers expect of a menu item.
  return (
    <DropdownMenuRadioItem
      value={tenant.slug}
      textValue={tenant.name}
      aria-label={tenant.name}
      aria-describedby={detail}
      className="items-start py-2 data-[state=checked]:text-primary-text"
    >
      <span className="flex min-w-0 flex-col">
        <span className={isActive ? "text-base font-semibold break-words" : "text-base break-words"}>
          {tenant.name}
        </span>
        <span id={detail} className="text-sm text-muted-foreground">
          {describe(membership)}
        </span>
      </span>
    </DropdownMenuRadioItem>
  );
}

/**
 * Where the studio name sits, for someone in more than one studio: a menu of their studios, each with
 * the role there and, as a guest, the spot's days. Choosing one makes it active (`PUT
 * /me/active-tenant`) and reloads `/me`; the console's keyed outlet then drops any half-filled form.
 */
function StudioSwitcher({ me, studio }: { me: Me; studio: Studio }): ReactElement {
  const { mutate, isPending, isError } = useChooseStudio();
  const choose = useCallback(
    (slug: string) => {
      if (slug !== studio.slug) {
        mutate(slug);
      }
    },
    [mutate, studio.slug],
  );
  return (
    <div className="flex flex-col gap-2">
      {/* Not modal: the page stays readable around the menu (Radix would aria-hide it with its links still focusable). */}
      <DropdownMenu modal={false}>
        <DropdownMenuTrigger asChild>
          <Button
            aria-label={m.switcher_trigger({ studio: studio.name })}
            isPending={isPending}
            className="w-full justify-between px-3 text-left"
          >
            <span className="min-w-0 font-semibold break-words lg:text-lg">{studio.name}</span>
            <Chevron />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="start"
          aria-label={m.switcher_label()}
          className="max-w-(--container-prose) min-w-(--radix-dropdown-menu-trigger-width)"
        >
          <DropdownMenuRadioGroup value={studio.slug} onValueChange={choose}>
            {me.memberships.map((membership) => (
              <StudioItem
                key={membership.tenant.slug}
                membership={membership}
                isActive={membership.tenant.slug === studio.slug}
              />
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      {isError ? <ErrorNote>{m.switcher_failed()}</ErrorNote> : undefined}
    </div>
  );
}

/** Where a brand would go: the studio's name, or for someone in several studios, the menu to switch. */
function StudioBrand({ session }: { session: ActiveSession }): ReactElement {
  return session.me.memberships.length > 1 ? (
    <StudioSwitcher me={session.me} studio={session.studio} />
  ) : (
    <p className="text-base font-semibold break-words text-foreground lg:text-lg">{session.studio.name}</p>
  );
}

export { StudioBrand, StudioSwitcher };
