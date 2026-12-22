import type { ReactElement } from "react";
import { lazy, Suspense } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import { IntakeForm } from "./IntakeForm.tsx";
import type { IntakeFormProps } from "./useIntakeForm.ts";

// The visitor's part of the footer, in its own chunk, as on the studio's other pages.
const VisitorFooter = lazy(async () => {
  const module = await import("@/features/visitor/VisitorFooter.tsx");
  return { default: module.VisitorFooter };
});

/** The form on the frame of a studio's public pages. */
function OpenIntake({ slug, intake, visitor, refreshRules, onGone }: IntakeFormProps): ReactElement {
  useDocumentTitle(m.intake_document_title({ studio: intake.studioName }));
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <main id={MAIN_ID} className="mx-auto w-full max-w-(--container-prose) flex-1 px-4 pt-8 sm:px-6 sm:pt-12">
        <IntakeForm slug={slug} intake={intake} visitor={visitor} refreshRules={refreshRules} onGone={onGone} />
      </main>
      <footer className="mx-auto flex w-full max-w-page flex-wrap items-start justify-end gap-4 px-4 pt-24 pb-8 sm:px-6">
        <Suspense>
          <VisitorFooter slug={slug} studio={intake.studioName} />
        </Suspense>
        <Preferences />
      </footer>
    </div>
  );
}

export { OpenIntake };
