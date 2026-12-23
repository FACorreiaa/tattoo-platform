import type { ReactElement } from "react";
import { useCallback } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { IntakeBackLink } from "./IntakeBackLink.tsx";
import { IntakeCard } from "./IntakeCard.tsx";
import { IntakeGate } from "./IntakeGate.tsx";
import type { Intake } from "./intakeQueries.ts";
import { isIntakeGone } from "./intakeQueries.ts";
import { LoadFailed } from "./LoadFailed.tsx";
import { useIntake } from "./useIntake.ts";

interface BodyProps {
  studio: ActiveSession["studio"];
  intake: Intake | undefined;
  error: unknown;
  onRetry: () => void;
}

/** The card; the request that is not there (any more); why it could not be loaded; or its shape, on its way. */
function Body({ studio, intake, error, onRetry }: BodyProps): ReactElement {
  if (isIntakeGone(error)) {
    return <ErrorNote>{m.inbox_not_found()}</ErrorNote>;
  }
  if (intake !== undefined) {
    return <IntakeCard studio={studio} intake={intake} />;
  }
  if (error !== undefined) {
    return <LoadFailed error={error} failed={m.inbox_card_failed} onRetry={onRetry} />;
  }
  return (
    <div aria-busy="true" className="flex flex-col gap-6">
      <output className="sr-only">{m.common_loading()}</output>
      <span aria-hidden="true" className="h-8 w-56 rounded-sm bg-muted motion-safe:animate-pulse" />
      <span aria-hidden="true" className="h-40 w-full rounded-sm bg-muted motion-safe:animate-pulse" />
    </div>
  );
}

function IntakeDetail({ studio, intakeId }: { studio: ActiveSession["studio"]; intakeId: string }): ReactElement {
  const { intake, error, retry } = useIntake(studio.slug, intakeId);
  return (
    <article className="flex flex-col gap-6">
      <IntakeBackLink />
      <Body studio={studio} intake={intake} error={error} onRetry={retry} />
    </article>
  );
}

/** `/app/intakes/{id}`, staff only: one tattoo request, and what the studio does with it. */
function IntakePage({ intakeId }: { intakeId: string }): ReactElement {
  const detail = useCallback(
    (studio: ActiveSession["studio"]) => <IntakeDetail key={intakeId} studio={studio} intakeId={intakeId} />,
    [intakeId],
  );
  return <IntakeGate>{detail}</IntakeGate>;
}

export { IntakePage };
