import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { ActiveSession } from "./RequireSession.tsx";
import { useRenderedStudio } from "./useRenderedStudio.ts";
import { useStudioChanged } from "./useStudioChanged.ts";

/** Said above the page once a write was refused, or `/me` moved, because the studio was switched in another tab. */
function StudioChangedNotice({ session }: { session: ActiveSession }): ReactElement | undefined {
  const switched = useRenderedStudio(session);
  const refused = useStudioChanged();
  return refused || switched ? <ErrorNote className="mb-6">{m.studio_changed()}</ErrorNote> : undefined;
}

export { StudioChangedNotice };
