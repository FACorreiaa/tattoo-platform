import type { ReactElement } from "react";

import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { Outcome } from "./writeOutcome.ts";

function takeFocus(words: HTMLElement | null): void {
  words?.focus();
}

/** What the last press came to. The words take focus when the button that was pressed is no longer there. */
function OutcomeNote({ outcome }: { outcome: Outcome }): ReactElement {
  const words = outcome.isError ? <ErrorNote>{outcome.text}</ErrorNote> : outcome.text;
  return outcome.takesFocus ? (
    <div ref={takeFocus} tabIndex={-1} className="text-sm text-muted-foreground">
      {words}
    </div>
  ) : (
    <div>{words}</div>
  );
}

export { OutcomeNote };
