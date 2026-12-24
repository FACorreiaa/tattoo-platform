import type { ReactElement } from "react";

import { ErrorNote } from "@/ui/ErrorNote.tsx";

/** Why nothing was sent, when that is about no single field: it takes the focus after a send (`useFocusOn`). */
function FocusNote({ children }: { children: string }): ReactElement {
  return (
    <div data-needs-answer="" tabIndex={-1}>
      <ErrorNote>{children}</ErrorNote>
    </div>
  );
}

export { FocusNote };
