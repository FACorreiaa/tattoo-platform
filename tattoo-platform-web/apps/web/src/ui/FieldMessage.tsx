import type { ReactElement } from "react";

import { ErrorIcon } from "./ErrorNote.tsx";
import type { FieldMessageIds } from "./fieldMessage.ts";

interface FieldMessageProps {
  ids: FieldMessageIds;
  error: string | undefined;
  description: string | undefined;
}

/**
 * Below a field: the error (danger icon and `destructive` text, never a fill) or, while there is none,
 * the help text in `muted-foreground`. The control points at it with `aria-describedby`.
 */
function FieldMessage({ ids, error, description }: FieldMessageProps): ReactElement | undefined {
  if (error !== undefined) {
    return (
      <p className="flex items-start gap-2 text-sm text-destructive">
        <ErrorIcon />
        <span id={ids.error}>{error}</span>
      </p>
    );
  }
  if (description !== undefined) {
    return (
      <p id={ids.description} className="text-sm text-muted-foreground">
        {description}
      </p>
    );
  }
  return undefined;
}

export { FieldMessage };
