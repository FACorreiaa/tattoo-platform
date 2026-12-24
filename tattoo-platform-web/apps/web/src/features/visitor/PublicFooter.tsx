import type { ReactElement } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";
import { useChunk } from "@/lib/useChunk.ts";

import type { VisitorFooter } from "./VisitorFooter.tsx";

interface PublicFooterProps {
  slug: string;
  /** The studio's name. */
  studio: string;
}

async function loadVisitorFooter(): Promise<typeof VisitorFooter> {
  const module = await import("./VisitorFooter.tsx");
  return module.VisitorFooter;
}

/**
 * The visitor's part of the footer (the consent notice, "Deixar de partilhar"), in its own chunk: it asks who the
 * visitor is after the page has painted, and costs the first load nothing but this stub. If it does not load, the
 * footer is without it.
 */
function LateVisitorFooter({ slug, studio }: PublicFooterProps): ReactElement | undefined {
  const { Part: Footer } = useChunk(loadVisitorFooter);
  return Footer === undefined ? undefined : <Footer slug={slug} studio={studio} />;
}

/** The footer of a studio's public pages: the visitor's part, and the language and theme. */
function PublicFooter({ slug, studio }: PublicFooterProps): ReactElement {
  return (
    <footer className="mx-auto flex w-full max-w-page flex-wrap items-start justify-end gap-4 px-4 pt-24 pb-8 sm:px-6">
      <LateVisitorFooter slug={slug} studio={studio} />
      <Preferences />
    </footer>
  );
}

export { PublicFooter };
