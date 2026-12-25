import type { ReactElement, ReactNode } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";
import { useChunk } from "@/lib/useChunk.ts";

import type { Page } from "./beacon.ts";
import type { VisitorFooter } from "./VisitorFooter.tsx";

interface PublicFooterProps {
  slug: string;
  /** The studio's name. */
  studio: string;
  /** The page it is on, where its openings are counted. A post's are a view of the post instead. */
  counted?: Page | undefined;
}

async function loadVisitorFooter(): Promise<typeof VisitorFooter> {
  const module = await import("./VisitorFooter.tsx");
  return module.VisitorFooter;
}

/**
 * The visitor's part of the footer (the consent notice, "Deixar de partilhar"), in its own chunk: it asks who the
 * visitor is after the page has painted, and costs the first load nothing but this stub. It also counts that the
 * page was opened. If it does not load, the footer is without it, and that visit is not counted.
 */
function LateVisitorFooter({ slug, studio, counted }: PublicFooterProps): ReactElement | undefined {
  const { Part } = useChunk(loadVisitorFooter);
  return Part === undefined ? undefined : <Part slug={slug} studio={studio} counted={counted} />;
}

/**
 * The footer of a studio's public pages: the visitor's part, and the language and theme. `children` come first, for
 * a page that shows the studio; a form leaves them out, so that nothing leads away from it.
 */
function PublicFooter({ slug, studio, counted, children }: PublicFooterProps & { children?: ReactNode }): ReactElement {
  return (
    <footer className="mx-auto flex w-full max-w-page flex-wrap items-start justify-end gap-4 px-4 pt-24 pb-8 sm:px-6">
      {children}
      <LateVisitorFooter slug={slug} studio={studio} counted={counted} />
      <Preferences />
    </footer>
  );
}

export { PublicFooter };
