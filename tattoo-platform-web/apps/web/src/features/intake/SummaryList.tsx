import type { ReactElement } from "react";
import { useCallback, useId } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorIcon } from "@/ui/ErrorNote.tsx";

import type { IntakeAnswers } from "./answers.ts";
import { SCREEN_TITLES } from "./labels.ts";
import { ReferenceImage } from "./ReferenceImage.tsx";
import type { ReferenceItem } from "./references.ts";
import type { StepId } from "./steps.ts";
import { stepsFor } from "./steps.ts";
import type { SummaryContext, SummaryRow } from "./summaryRows.ts";
import { summaryRows } from "./summaryRows.ts";

/** What there is to know about an image that has not been sent, in words. */
function ThumbState({ state }: Pick<ReferenceItem, "state">): ReactElement | undefined {
  if (state === "uploading") {
    return <p className="text-sm text-muted-foreground">{m.intake_refs_sending()}</p>;
  }
  // Not an alert: it says how things are, and "Enviar" says what to do about it.
  return state === "failed" ? (
    <p className="flex items-start gap-1 text-sm text-destructive">
      <ErrorIcon />
      {m.intake_refs_unsent()}
    </p>
  ) : undefined;
}

/** The images, small: which ones go with the request, and which are not there yet. */
function ReferenceThumbs({ items }: { items: readonly ReferenceItem[] }): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <dt className="text-sm text-muted-foreground">{m.intake_summary_refs()}</dt>
      <dd>
        <ul className="flex flex-wrap gap-2">
          {items.map((item, index) => (
            <li key={item.id} className="flex w-24 flex-col gap-1">
              <ReferenceImage item={item} number={index + 1} />
              <ThumbState state={item.state} />
            </li>
          ))}
        </ul>
      </dd>
    </div>
  );
}

function Row({ label, value }: SummaryRow): ReactElement {
  return (
    <div className="flex flex-col">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="text-base wrap-anywhere whitespace-pre-line">{value}</dd>
    </div>
  );
}

interface SummarySectionProps {
  step: StepId;
  rows: readonly SummaryRow[];
  references: readonly ReferenceItem[];
  isDisabled: boolean;
  onEdit?: ((step: StepId) => void) | undefined;
}

function SummarySection({ step, rows, references, isDisabled, onEdit }: SummarySectionProps): ReactElement {
  const titleId = useId();
  const title = SCREEN_TITLES[step]();
  const edit = useCallback(() => {
    onEdit?.(step);
  }, [onEdit, step]);
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 border-t border-border pt-4">
      <div className="flex min-h-11 items-center justify-between gap-4">
        <h2 id={titleId} className="text-lg font-medium">
          {title}
        </h2>
        {onEdit !== undefined && (
          <Button aria-label={m.intake_edit_step({ step: title })} isDisabled={isDisabled} onPress={edit}>
            {m.intake_edit()}
          </Button>
        )}
      </div>
      <dl className="flex flex-col gap-4">
        {rows.map(({ label, value }) => (
          <Row key={label} label={label} value={value} />
        ))}
        {references.length > 0 && <ReferenceThumbs items={references} />}
      </dl>
    </section>
  );
}

interface SummaryListProps extends SummaryContext {
  answers: IntakeAnswers;
  references: readonly ReferenceItem[];
  /** Opens a step to change its answers; left out once the intake was sent. */
  onEdit?: ((step: StepId) => void) | undefined;
  /** The way back to each step is held, while the request is on its way. */
  isDisabled?: boolean | undefined;
}

const NO_REFERENCES: readonly ReferenceItem[] = [];

/** Every answer, step by step. The images are the idea's. */
function SummaryList(props: SummaryListProps): ReactElement {
  const { answers, references, onEdit, isDisabled = false, client, intake } = props;
  return (
    <div className="flex flex-col gap-8">
      {stepsFor(intake.styles.length > 0).map((step) => (
        <SummarySection
          key={step}
          step={step}
          rows={summaryRows(step, answers, { client, intake })}
          references={step === "idea" ? references : NO_REFERENCES}
          isDisabled={isDisabled}
          onEdit={onEdit}
        />
      ))}
    </div>
  );
}

export { SummaryList };
