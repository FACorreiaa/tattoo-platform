import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { MessagePage } from "@/features/public/MessagePage.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import type { StudioLookup } from "./loadStudio.ts";

/**
 * Where the first tattoo will go, until studios can upload one: a full-bleed `surface` field with the
 * studio's initial set large in the display face, one tone up. Typographic, no stock image, no
 * illustration (DESIGN.md section 9). The canvas fade at its foot keeps the name readable (section 6).
 */
function HeroPlaceholder({ name }: { name: string }): ReactElement {
  const initial = name.trim().charAt(0).toLocaleUpperCase();
  return (
    <div
      aria-hidden="true"
      className="relative aspect-4/5 w-full overflow-hidden bg-surface sm:aspect-video lg:aspect-21/9"
    >
      <svg
        className="absolute inset-0 size-full font-display text-line"
        viewBox="0 0 100 100"
        preserveAspectRatio="xMidYMid meet"
      >
        <text x="50" y="46" fill="currentColor" fontSize="80" textAnchor="middle" dominantBaseline="central">
          {initial}
        </text>
      </svg>
      <div className="absolute inset-x-0 bottom-0 h-1/2 bg-linear-to-t from-canvas to-transparent" />
    </div>
  );
}

/** `/{slug}`: the studio's public page. Phone first; visitors arrive from an Instagram bio link. */
function StudioPage({ name }: { name: string }): ReactElement {
  useDocumentTitle(name);
  return (
    <div className="flex min-h-dvh flex-col bg-canvas text-fg">
      <main id={MAIN_ID} className="flex-1">
        <section aria-labelledby="studio-name">
          <HeroPlaceholder name={name} />
          <div className="relative mx-auto -mt-24 flex w-full max-w-page flex-col gap-4 px-4 sm:px-6 lg:-mt-32">
            <h1
              id="studio-name"
              className="font-display text-4xl font-normal tracking-display text-balance md:text-5xl"
            >
              {name}
            </h1>
            <p className="max-w-(--container-prose) text-lg text-fg-muted">{m.studio_portfolio_soon()}</p>
          </div>
        </section>
      </main>
      <footer className="mx-auto flex w-full max-w-page justify-end px-4 pt-24 pb-8 sm:px-6">
        <LocaleSwitcher />
      </footer>
    </div>
  );
}

/** The loader's answer: the studio, or a localized "not found" for an unknown slug. */
function StudioRoute({ lookup }: { lookup: StudioLookup }): ReactElement {
  if (!lookup.found) {
    return <MessagePage title={m.studio_not_found_title()} body={m.studio_not_found_body()} />;
  }
  return <StudioPage name={lookup.studio.name} />;
}

export { StudioRoute };
