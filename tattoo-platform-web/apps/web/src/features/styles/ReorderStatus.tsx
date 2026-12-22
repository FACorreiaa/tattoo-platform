import type { ReactElement } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { stylesFailureMessage } from "./stylesQueries.ts";
import type { Reorder } from "./useReorder.ts";

/** What the last move did, said to a screen reader, and why it failed when it did. */
function ReorderStatus({ reorder }: { reorder: Reorder }): ReactElement {
  return (
    <>
      <output className="sr-only">{reorder.said}</output>
      {reorder.error === null || isStudioSwitch(reorder.error) ? undefined : (
        <ErrorNote>{stylesFailureMessage(reorder.error)}</ErrorNote>
      )}
    </>
  );
}

export { ReorderStatus };
