import type { ReactElement } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { IntakeActions } from "./IntakeActions.tsx";
import { IntakeCardTitle } from "./IntakeCardTitle.tsx";
import { IntakeFacts } from "./IntakeFacts.tsx";
import { IntakeImages } from "./IntakeImages.tsx";
import type { Intake } from "./intakeQueries.ts";
import { IntakeReply } from "./IntakeReply.tsx";

interface IntakeCardProps {
  studio: ActiveSession["studio"];
  intake: Intake;
}

/** One tattoo request: the reply first, then what the studio does with it, then everything the visitor gave. */
function IntakeCard({ studio, intake }: IntakeCardProps): ReactElement {
  useDocumentTitle(`${intake.name} · ${studio.name}`);
  return (
    <>
      <IntakeCardTitle intake={intake} />
      <div className="flex flex-col gap-3">
        <IntakeReply quote={intake.quote} />
        <IntakeActions studioSlug={studio.slug} intake={intake} />
      </div>
      <div className="grid gap-8 pt-2 lg:grid-cols-2 lg:gap-12">
        <div className="flex min-w-0 flex-col gap-8">
          <section aria-labelledby="intake-idea" className="flex flex-col gap-4">
            <h2 id="intake-idea" className="text-xl font-semibold">
              {m.inbox_idea_title()}
            </h2>
            <p className="max-w-(--container-prose) text-base wrap-anywhere whitespace-pre-line text-foreground">
              {intake.idea}
            </p>
          </section>
          <IntakeImages intake={intake} />
        </div>
        <IntakeFacts intake={intake} />
      </div>
    </>
  );
}

export { IntakeCard };
