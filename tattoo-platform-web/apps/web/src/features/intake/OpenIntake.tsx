import type { ReactElement } from "react";

import { PublicFooter } from "@/features/visitor/PublicFooter.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import type { IntakeFormProps } from "./formState.ts";
import { IntakeForm } from "./IntakeForm.tsx";

/** The form on the frame of a studio's public pages. */
function OpenIntake({ slug, intake, visitor, refreshRules, onGone }: IntakeFormProps): ReactElement {
  useDocumentTitle(m.intake_document_title({ studio: intake.studioName }));
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <main id={MAIN_ID} className="mx-auto w-full max-w-(--container-prose) flex-1 px-4 pt-8 sm:px-6 sm:pt-12">
        <IntakeForm slug={slug} intake={intake} visitor={visitor} refreshRules={refreshRules} onGone={onGone} />
      </main>
      <PublicFooter slug={slug} studio={intake.studioName} counted="intake_open" />
    </div>
  );
}

export { OpenIntake };
