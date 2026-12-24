import { ChevronsUpDownIcon, CircleUserRoundIcon, LogOutIcon } from "lucide-react";
import type { ReactElement } from "react";
import { useCallback, useRef } from "react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.tsx";
import { useRefocus } from "@/features/i18n/refocus.ts";
import { PreferenceItems } from "@/features/theme/PreferenceItems.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { useSignOut } from "./useSignOut.ts";

/**
 * What is the person's own rather than the studio's: the language, the appearance and signing out, behind their
 * email. The email shows from `lg` up; on a phone the button is an icon and the menu says the email. A failed
 * sign-out is told beside the button, since the menu has closed by then.
 */
function AccountMenu({ email }: { email: string }): ReactElement {
  const trigger = useRef<HTMLButtonElement>(null);
  useRefocus(trigger);
  const { mutate, isPending, isError } = useSignOut();
  const signOut = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <>
      {isError ? (
        <div className="max-lg:order-last max-lg:w-full">
          <ErrorNote>{m.session_sign_out_failed()}</ErrorNote>
        </div>
      ) : undefined}
      {/* Not modal, as the studio menu: the page stays readable around it. */}
      <DropdownMenu modal={false}>
        <DropdownMenuTrigger asChild>
          <Button
            ref={trigger}
            isPending={isPending}
            className="shrink-0 border-transparent px-3 text-muted-foreground lg:w-full lg:justify-start"
          >
            <CircleUserRoundIcon aria-hidden="true" strokeWidth={1.5} className="size-5 shrink-0" />
            <span className="sr-only">{`${m.account_menu()} `}</span>
            <span className="min-w-0 truncate text-sm max-lg:sr-only">{email}</span>
            <ChevronsUpDownIcon
              aria-hidden="true"
              strokeWidth={1.5}
              className="ml-auto size-4 shrink-0 max-lg:hidden"
            />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="end"
          aria-label={m.account_menu()}
          className="max-w-(--container-prose) lg:min-w-(--radix-dropdown-menu-trigger-width)"
        >
          <DropdownMenuLabel className="px-3 break-words lg:hidden">{email}</DropdownMenuLabel>
          <DropdownMenuSeparator className="lg:hidden" />
          <PreferenceItems />
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={signOut}>
            <LogOutIcon aria-hidden="true" strokeWidth={1.5} />
            {m.session_sign_out()}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  );
}

export { AccountMenu };
