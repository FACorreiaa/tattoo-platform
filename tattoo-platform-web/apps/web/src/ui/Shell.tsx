import type { ReactElement, ReactNode } from "react";
import { useCallback } from "react";
import { Dialog, DialogTrigger, Heading, Modal, ModalOverlay } from "react-aria-components";

import { m } from "@/paraglide/messages.js";

import { Button } from "./Button.tsx";
import { MAIN_ID } from "./mainId.ts";
import { useMediaQuery } from "./useMediaQuery.ts";

interface ShellProps {
  /** Where a brand would go: the studio's name (DESIGN.md: there is no product wordmark). */
  brand: ReactNode;
  /** The navigation's content; the shell supplies the `nav` landmark around it. */
  nav: ReactNode;
  /** Below the navigation: the locale switcher and sign-out. */
  utilities: ReactNode;
  /** Open the phone menu sheet on mount, so a remount (a locale change) does not close it. */
  menuOpenOnMount?: boolean | undefined;
  children: ReactNode;
}

/** Tailwind's `lg`, the breakpoint DESIGN.md section 5 switches the console layout at. */
const DESKTOP = "(min-width: 64rem)";

function SkipLink(): ReactElement {
  return (
    <a
      href={`#${MAIN_ID}`}
      className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-30 focus:inline-flex focus:min-h-11 focus:items-center focus:rounded-md focus:bg-popover focus:px-4 focus:text-base focus:font-medium focus:text-foreground"
    >
      {m.shell_skip_to_content()}
    </a>
  );
}

/** 20 px, 1.5 px stroke, `currentColor`: three lines, and a cross. */
function MenuIcon({ open }: { open: boolean }): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d={open ? "m5 5 10 10M15 5 5 15" : "M3.75 6h12.5M3.75 10h12.5M3.75 14h12.5"} />
    </svg>
  );
}

interface SheetProps {
  nav: ReactNode;
  utilities: ReactNode;
}

function SheetContent({ nav, utilities, close }: SheetProps & { close: () => void }): ReactElement {
  return (
    <>
      <div className="flex items-center justify-between gap-4">
        <Heading slot="title" className="text-xl font-semibold">
          {m.shell_menu_open()}
        </Heading>
        <Button variant="ghost" aria-label={m.shell_menu_close()} onPress={close} className="px-3">
          <MenuIcon open />
        </Button>
      </div>
      <nav aria-label={m.shell_nav_label()}>{nav}</nav>
      <div className="flex flex-col gap-3 border-t border-border pt-6">{utilities}</div>
    </>
  );
}

/** Below `lg`: the navigation, locale switcher and sign-out in a sheet that rises from the bottom edge. */
function MenuSheet({ nav, utilities, openOnMount }: SheetProps & { openOnMount: boolean }): ReactElement {
  const content = useCallback(
    ({ close }: { close: () => void }) => <SheetContent nav={nav} utilities={utilities} close={close} />,
    [nav, utilities],
  );
  return (
    <DialogTrigger defaultOpen={openOnMount}>
      <Button variant="ghost">
        <MenuIcon open={false} />
        {m.shell_menu_open()}
      </Button>
      <ModalOverlay
        isDismissable
        className="fixed inset-0 z-20 flex items-end bg-scrim data-entering:animate-fade-in data-exiting:animate-fade-out"
      >
        <Modal className="max-h-dvh w-full overflow-y-auto rounded-t-lg border-t border-input bg-popover shadow-lg data-entering:animate-sheet-in data-exiting:animate-sheet-out">
          <Dialog className="flex flex-col gap-6 px-4 pt-3 pb-8">{content}</Dialog>
        </Modal>
      </ModalOverlay>
    </DialogTrigger>
  );
}

/**
 * The console frame (DESIGN.md sections 5 and 8). A skip link is the first focusable element. From `lg`
 * up, a fixed sidebar one surface step above the canvas holds the studio name, the `nav` and the
 * utilities; below it, a top bar holds the studio name and a menu button that opens the same content
 * in a bottom sheet. Only one of the two is mounted, so nothing in them renders twice.
 */
function Shell({ brand, nav, utilities, menuOpenOnMount = false, children }: ShellProps): ReactElement {
  const desktop = useMediaQuery(DESKTOP);
  const content = (
    <main
      id={MAIN_ID}
      tabIndex={-1}
      className="min-w-0 flex-1 px-4 py-8 outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring focus-visible:outline-solid lg:px-12 lg:py-12"
    >
      <div className="mx-auto w-full max-w-page">{children}</div>
    </main>
  );
  if (desktop) {
    return (
      <div className="flex min-h-dvh bg-background text-foreground">
        <SkipLink />
        <header className="sticky top-0 flex h-dvh w-64 shrink-0 flex-col gap-8 overflow-y-auto bg-card px-4 py-6">
          <div className="px-3">{brand}</div>
          <nav aria-label={m.shell_nav_label()}>{nav}</nav>
          <div className="mt-auto flex flex-col gap-3">{utilities}</div>
        </header>
        {content}
      </div>
    );
  }
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <SkipLink />
      <header className="flex items-center justify-between gap-4 bg-card py-2 pr-2 pl-4">
        <div className="min-w-0">{brand}</div>
        <MenuSheet nav={nav} utilities={utilities} openOnMount={menuOpenOnMount} />
      </header>
      {content}
    </div>
  );
}

export type { ShellProps };
export { Shell };
