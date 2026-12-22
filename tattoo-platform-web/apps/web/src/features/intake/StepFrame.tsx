import type { ReactElement, ReactNode, SyntheticEvent } from "react";
import { useCallback } from "react";

import { Progress } from "@/components/ui/progress.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import type { ScreenId } from "./steps.ts";
import { screenBefore, SCREENS, STEPS } from "./steps.ts";

const FULL = 100;

interface StepFrameProps {
  studioName: string;
  screen: ScreenId;
  title: string;
  /** What stands in the way that is about no single answer. */
  notes: readonly string[];
  isSending: boolean;
  onSubmit: () => void;
  onBack: (screen: ScreenId) => void;
  children: ReactNode;
}

/** "Passo 2 de 4", or on the summary that only sending is left. */
function progressText(screen: ScreenId): string {
  return screen === "summary"
    ? m.intake_progress_last()
    : m.intake_progress({ step: String(STEPS.indexOf(screen) + 1), total: String(STEPS.length) });
}

/** Whose form it is, how far along it is, and the screen's title. */
function StepHeader({
  studioName,
  screen,
  title,
}: Pick<StepFrameProps, "screen" | "studioName" | "title">): ReactElement {
  const progress = progressText(screen);
  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-muted-foreground">{studioName}</p>
      <div className="flex flex-col gap-2">
        <p className="text-sm text-muted-foreground">{progress}</p>
        <Progress aria-label={m.intake_progress_label()} value={(SCREENS.indexOf(screen) / STEPS.length) * FULL} />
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
  const { studioName, screen, title, notes, isSending, onSubmit, onBack, children } = props;
  const before = screenBefore(screen);
  const submit = useCallback(
    (event: SyntheticEvent) => {
      event.preventDefault();
      onSubmit();
    },
    [onSubmit],
  );
  const back = useCallback(() => {
    if (before !== undefined) {
      onBack(before);
    }
  }, [before, onBack]);
  return (
    <>
      <StepHeader studioName={studioName} screen={screen} title={title} />
      <form noValidate onSubmit={submit} className="flex flex-col gap-8">
        {children}
        {notes.map((note) => (
          // Focus comes here when the note is why the visitor is still on this screen (`useFocusOn`).
          <div key={note} tabIndex={-1} data-needs-answer>
            <ErrorNote>{note}</ErrorNote>
          </div>
        ))}
        <div className="flex flex-col gap-2 sm:flex-row-reverse sm:justify-end sm:gap-4">
          <Button type="submit" variant="primary" isPending={isSending}>
            {screen === "summary" ? m.intake_submit() : m.intake_next()}
          </Button>
          {before !== undefined && <Button onPress={back}>{m.intake_back()}</Button>}
        </div>
      </form>
    </>
  );
}

export { StepFrame };
