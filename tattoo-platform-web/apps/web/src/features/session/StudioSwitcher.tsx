import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";
import type { Selection } from "react-aria-components";
import { Menu, MenuItem, MenuTrigger, Popover, Text } from "react-aria-components";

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

/** The active studio's mark: a check, so the choice is not told by colour alone. */
function Check({ shown }: { shown: boolean }): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className={shown ? "size-5 shrink-0" : "invisible size-5 shrink-0"}
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="m4.75 10.5 3.5 3.5 7-8" />
    </svg>
  );
}

function StudioItem({ membership }: { membership: Membership }): ReactElement {
  const { tenant } = membership;
  return (
    <MenuItem
      id={tenant.slug}
      textValue={tenant.name}
      className="flex min-h-11 cursor-default items-start gap-3 px-3 py-2 text-foreground outline-none data-focus-visible:outline-2 data-focus-visible:-outline-offset-2 data-focus-visible:outline-ring data-focus-visible:outline-solid data-focused:bg-muted data-selected:text-primary-text"
    >
      {({ isSelected }) => (
        <>
          <Check shown={isSelected} />
          <span className="flex min-w-0 flex-col">
            <Text slot="label" className={isSelected ? "text-base font-semibold break-words" : "text-base break-words"}>
              {tenant.name}
            </Text>
            <Text slot="description" className="text-sm text-muted-foreground">
              {describe(membership)}
            </Text>
          </span>
        </>
      )}
    </MenuItem>
  );
}

/**
 * Where the studio name sits, for someone in more than one studio: a menu of their studios, each with
 * the role there and, as a guest, the spot's days. Choosing one makes it active (`PUT
 * /me/active-tenant`) and reloads `/me`; the console's keyed outlet then drops any half-filled form.
 */
function StudioSwitcher({ me, studio }: { me: Me; studio: Studio }): ReactElement {
  const { mutate, isPending, isError } = useChooseStudio();
  const selected = useMemo(() => new Set([studio.slug]), [studio.slug]);
  const choose = useCallback(
    (keys: Selection) => {
      const [key] = keys === "all" ? [] : keys;
      if (typeof key === "string" && key !== studio.slug) {
        mutate(key);
      }
    },
    [mutate, studio.slug],
  );
  return (
    <div className="flex flex-col gap-2">
      <MenuTrigger>
        <Button
          aria-label={m.switcher_trigger({ studio: studio.name })}
          isPending={isPending}
          className="w-full justify-between px-3 text-left"
        >
          <span className="min-w-0 font-semibold break-words lg:text-lg">{studio.name}</span>
          <Chevron />
        </Button>
        <Popover
          placement="bottom start"
          className="max-w-(--container-prose) min-w-(--trigger-width) overflow-auto rounded-lg border border-input bg-popover shadow-lg"
        >
          <Menu
            aria-label={m.switcher_label()}
            selectionMode="single"
            selectedKeys={selected}
            onSelectionChange={choose}
            className="flex flex-col py-1 outline-none data-focus-visible:outline-2 data-focus-visible:-outline-offset-2 data-focus-visible:outline-ring data-focus-visible:outline-solid"
          >
            {me.memberships.map((membership) => (
              <StudioItem key={membership.tenant.slug} membership={membership} />
            ))}
          </Menu>
        </Popover>
      </MenuTrigger>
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
