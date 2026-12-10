import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { useStudioChanged } from "./useStudioChanged.ts";

/** Said above the page once a write was refused because the studio was switched in another tab. */
function StudioChangedNotice(): ReactElement | undefined {
  const changed = useStudioChanged();
  return changed ? <ErrorNote className="mb-6">{m.studio_changed()}</ErrorNote> : undefined;
}

export { StudioChangedNotice };
