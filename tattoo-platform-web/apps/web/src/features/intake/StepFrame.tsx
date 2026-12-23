import type { ReactElement, ReactNode, SyntheticEvent } from "react";
import { useCallback } from "react";

import { Progress } from "@/components/ui/progress.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import type { ScreenId, StepId } from "./steps.ts";
import { StyleActions } from "./StyleActions.tsx";
import type { StyleChoice } from "./useStyleChoice.ts";

const FULL = 100;

interface StepFrameProps {
  studioName: string;
  steps: readonly StepId[];
  screen: ScreenId;
  title: string;
  /** What stands in the way that is about no single answer. */
  notes: readonly string[];
  isSending: boolean;
  /** The style step's own ways on, in place of "Continuar". */
  styleChoice: StyleChoice;
  onSubmit: () => void;
  /** "Voltar"; left out on the first step. */
  onBack: (() => void) | undefined;
  children: ReactNode;
}

/** "Passo 2 de 4", or on the summary that only sending is left. */
function progressText(steps: readonly StepId[], screen: ScreenId): string {
  return screen === "summary"
    ? m.intake_progress_last()
    : m.intake_progress({ step: String(steps.indexOf(screen) + 1), total: String(steps.length) });
}

/** Whose form it is, how far along it is, and the screen's title. */
function StepHeader({
  studioName,
  steps,
  screen,
  title,
}: Pick<StepFrameProps, "screen" | "steps" | "studioName" | "title">): ReactElement {
  const progress = progressText(steps, screen);
  const done = screen === "summary" ? steps.length : steps.indexOf(screen);
  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-muted-foreground">{studioName}</p>
      <div className="flex flex-col gap-2">
        <p className="text-sm text-muted-foreground">{progress}</p>
        <Progress aria-label={m.intake_progress_label()} value={(done / steps.length) * FULL} />
      </div>
      {/* Focus comes here between steps, so the heading says how far along it is, too. */}
      <h1 tabIndex={-1} className={PAGE_TITLE}>
        <span className="sr-only">{`${progress}: `}</span>
        {title}
      </h1>
    </div>
  );
}

/** One screen of the form: its header, its questions, and on or back. */
function StepFrame(props: StepFrameProps): ReactElement {
  const { studioName, steps, screen, title, notes, isSending, styleChoice, onSubmit, onBack, children } = props;
  const submit = useCallback(
    (event: SyntheticEvent) => {
      event.preventDefault();
      onSubmit();
    },
    [onSubmit],
  );
  return (
    <>
      <StepHeader studioName={studioName} steps={steps} screen={screen} title={title} />
      <form noValidate onSubmit={submit} className="flex flex-col gap-8">
        {/* A change made while the request is on its way would neither be sent nor kept. Not a group to be read out. */}
        <fieldset role="presentation" disabled={isSending} className="flex min-w-0 flex-col gap-8">
          {children}
        </fieldset>
        {notes.map((note) => (
          // Focus comes here when the note is why the visitor is still on this screen (`useFocusOn`).
          <div key={note} tabIndex={-1} data-needs-answer>
            <ErrorNote>{note}</ErrorNote>
          </div>
        ))}
        <div className="flex flex-col gap-2 sm:flex-row-reverse sm:flex-wrap sm:justify-end sm:gap-4">
          {screen === "style" ? (
            <StyleActions
              isPicked={styleChoice.isPicked}
              isDisabled={isSending}
              confirm={styleChoice.confirm}
              another={styleChoice.another}
              unsure={styleChoice.unsure}
            />
          ) : (
            <Button type="submit" variant="primary" isPending={isSending}>
              {screen === "summary" ? m.intake_submit() : m.intake_next()}
            </Button>
          )}
          {onBack !== undefined && (
            <Button isDisabled={isSending} onPress={onBack}>
              {m.intake_back()}
            </Button>
          )}
        </div>
      </form>
    </>
  );
}

export { StepFrame };
