import type { MouseEvent, ReactElement, RefObject } from "react";
import { useEffect, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import { AskLink } from "./AskLink.tsx";
import { SERVICES_ID, WORK_ID } from "./partIds.ts";

/**
 * Goes to a part of this page, and the focus with it. Not by the link's own address: the router would take that for a
 * visit, and ask the API for the whole page again.
 */
function goTo(event: MouseEvent<HTMLAnchorElement>): void {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
    return;
  }
  event.preventDefault();
  const part = document.querySelector<HTMLElement>(event.currentTarget.hash);
  part?.scrollIntoView();
  part?.focus({ preventScroll: true });
}

/** The header's own height (`min-h-16`): what is under it is out of view. */
const BELOW_HEADER = { rootMargin: "-64px 0px 0px" };

/** Whether `target` is on the screen; true until the browser says. */
function useInView(target: RefObject<Element | null>): boolean {
  const [inView, setInView] = useState(true);
  useEffect(() => {
    if (target.current === null) {
      return undefined;
    }
    const observer = new IntersectionObserver((entries) => {
      setInView(entries.at(-1)?.isIntersecting ?? true);
    }, BELOW_HEADER);
    observer.observe(target.current);
    return () => {
      observer.disconnect();
    };
  }, [target]);
  return inView;
}

function PartLink({ id, label }: { id: string; label: string }): ReactElement {
  return (
    <a
      href={`#${id}`}
      onClick={goTo}
      className="inline-flex min-h-11 items-center text-base decoration-1 underline-offset-4 hover:underline"
    >
      {label}
    </a>
  );
}

/**
 * The top of `/{slug}` from `sm` up, where it stays while the page scrolls: the studio's name, the parts of the page
 * that are there, and "Pedir orçamento", in the ink only while the hero's own is out of view. A phone has the hero's
 * bar at its foot instead. `data-head-bar` keeps what has focus clear of it (base.css).
 */
function StudioHeader({
  slug,
  name,
  hasWork,
  hasServices,
  heroAsk,
}: {
  slug: string;
  name: string;
  hasWork: boolean;
  hasServices: boolean;
  /** The hero's "Pedir orçamento". */
  heroAsk: RefObject<Element | null>;
}): ReactElement {
  const look = useInView(heroAsk) ? "ghost" : "primary";
  return (
    <header data-head-bar="" className="sticky top-0 z-10 border-b border-border bg-background max-sm:hidden">
      <div className="mx-auto flex min-h-16 w-full max-w-page items-center gap-6 px-6 py-2">
        <a
          href={`#${MAIN_ID}`}
          onClick={goTo}
          className="mr-auto flex min-h-11 min-w-0 items-center font-serif text-xl font-medium tracking-display"
        >
          <span className="truncate">{name}</span>
        </a>
        {(hasWork || hasServices) && (
          <nav aria-label={m.studio_nav_label()} className="flex shrink-0 gap-6">
            {hasWork && <PartLink id={WORK_ID} label={m.studio_gallery_title()} />}
            {hasServices && <PartLink id={SERVICES_ID} label={m.offer_title()} />}
          </nav>
        )}
        <AskLink slug={slug} look={look} className="inline-flex min-h-11 shrink-0 px-4" />
      </div>
    </header>
  );
}

export { StudioHeader };
