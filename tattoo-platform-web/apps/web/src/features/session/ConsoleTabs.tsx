import { EllipsisIcon } from "lucide-react";
import type { ReactElement } from "react";
import { lazy, Suspense, useCallback, useEffect, useRef, useState } from "react";

import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { MoreSheet as MoreSheetComponent } from "./MoreSheet.tsx";
import type { NavGroup } from "./navItems.ts";
import { NavLink } from "./NavLink.tsx";
import { navStyles, usePathname } from "./navStyles.ts";

interface TabsProps {
  /** The active studio, whose new requests the badge counts. */
  studioSlug: string;
  /** What the person may open (`navGroups`). */
  groups: readonly NavGroup[];
}

async function loadMoreSheet(): Promise<{ default: typeof MoreSheetComponent }> {
  const { MoreSheet } = await import("./MoreSheet.tsx");
  return { default: MoreSheet };
}

const MoreSheet = lazy(loadMoreSheet);

/** Fetches the sheet ahead of the first press. If that fails, the press tries again. */
async function preloadMoreSheet(): Promise<void> {
  try {
    await loadMoreSheet();
  } catch {
    // Offline for a moment: nothing to say until the person asks for it.
  }
}

/** The last tab: the groups the bar has no room for, in a sheet. It is current while one of their pages is. */
function More({ studioSlug, groups }: TabsProps): ReactElement {
  const pathname = usePathname();
  const button = useRef<HTMLButtonElement>(null);
  const [isOpen, setIsOpen] = useState(false);
  // Mounted by the first press and kept, so that it can slide out as well as in.
  const [isMounted, setIsMounted] = useState(false);
  const open = useCallback(() => {
    setIsMounted(true);
    setIsOpen(true);
  }, []);
  const close = useCallback(() => {
    setIsOpen(false);
  }, []);
  const refocus = useCallback((event: Event) => {
    event.preventDefault();
    button.current?.focus();
  }, []);
  useEffect(() => {
    void preloadMoreSheet();
  }, []);
  const current = groups.some(({ items }) => items.some((item) => item.current(pathname)));
  return (
    <>
      <Button
        ref={button}
        aria-haspopup="dialog"
        aria-expanded={isOpen}
        aria-current={current || undefined}
        onPress={open}
        className={cn(navStyles("tab", current), "border-0")}
      >
        <EllipsisIcon aria-hidden="true" strokeWidth={1.5} className="size-5 shrink-0" />
        <span className="min-w-0">{m.nav_more()}</span>
      </Button>
      {isMounted ? (
        <Suspense>
          <MoreSheet
            studioSlug={studioSlug}
            groups={groups}
            isOpen={isOpen}
            onOpenChange={setIsOpen}
            onClosed={refocus}
            onChoose={close}
          />
        </Suspense>
      ) : undefined}
    </>
  );
}

/**
 * Below `lg`: the everyday screens as tabs at the foot of the screen, under the thumb, and "Mais" for the
 * rest when there is a rest. Nothing for someone who may open nothing.
 */
function ConsoleTabs({ studioSlug, groups }: TabsProps): ReactElement | undefined {
  const [everyday, ...rest] = groups;
  if (everyday === undefined) {
    return undefined;
  }
  return (
    <nav aria-label={m.shell_nav_label()}>
      <ul className="mx-auto flex max-w-(--container-prose) gap-0.5">
        {everyday.items.map((item) => (
          <li key={item.to} className="min-w-0 flex-1">
            <NavLink item={item} shape="tab" studioSlug={studioSlug} />
          </li>
        ))}
        {rest.length === 0 ? undefined : (
          <li className="min-w-0 flex-1">
            <More studioSlug={studioSlug} groups={rest} />
          </li>
        )}
      </ul>
    </nav>
  );
}

export { ConsoleTabs };
