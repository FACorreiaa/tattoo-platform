import type { ReactElement } from "react";
import { lazy, Suspense } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";

// The visitor's part of the footer, in its own chunk, as on the studio's other pages.
const VisitorFooter = lazy(async () => {
  const module = await import("@/features/visitor/VisitorFooter.tsx");
  return { default: module.VisitorFooter };
});

/** The footer of a studio's public pages. */
function FormFooter({ slug, studio }: { slug: string; studio: string }): ReactElement {
  return (
    <footer className="mx-auto flex w-full max-w-page flex-wrap items-start justify-end gap-4 px-4 pt-24 pb-8 sm:px-6">
      <Suspense>
        <VisitorFooter slug={slug} studio={studio} />
      </Suspense>
      <Preferences />
    </footer>
  );
}

export { FormFooter };
