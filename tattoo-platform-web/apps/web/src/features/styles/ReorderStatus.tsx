import type { ReactElement } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { stylesFailureMessage } from "./stylesQueries.ts";
import type { Reorder } from "./useReorder.ts";

/** What the last move did, said to a screen reader. */
function ReorderSaid({ reorder }: { reorder: Reorder }): ReactElement {
  return <output className="sr-only">{reorder.said}</output>;
}

/** Why the last move failed, when it did. */
function ReorderError({ reorder }: { reorder: Reorder }): ReactElement | undefined {
  return reorder.error === null || isStudioSwitch(reorder.error) ? undefined : (
    <ErrorNote>{stylesFailureMessage(reorder.error)}</ErrorNote>
  );
}

export { ReorderError, ReorderSaid };
