import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { ActiveSession } from "./RequireSession.tsx";
import { useRenderedStudio } from "./useRenderedStudio.ts";
import { useStudioChanged } from "./useStudioChanged.ts";

/** An information mark: a 1.5 px outline circle with an "i", in `currentColor`. */
function InfoIcon(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <circle cx="10" cy="10" r="7.25" />
      <path d="M10 9v4.5M10 6.5h.01" />
    </svg>
  );
}

/**
 * Said above the page when a request was refused, or `/me` moved, because the studio was switched in
 * another tab. It is news, not a failure: neutral text with an information mark, in an `output` (a
 * polite live region) that is always there, so the sentence is announced when it appears. It goes
 * when this tab switches studio itself, and when `/me` shows the tab was in the active studio after all.
 */
function StudioChangedNotice({ session }: { session: ActiveSession }): ReactElement {
  const switched = useRenderedStudio(session);
  const refused = useStudioChanged();
  const shown = refused || switched;
  return (
    <output className={shown ? "mb-6 flex items-start gap-2 text-sm text-muted-foreground" : undefined}>
      {shown ? (
        <>
          <InfoIcon />
          <span>{m.studio_changed()}</span>
        </>
      ) : undefined}
    </output>
  );
}

export { StudioChangedNotice };
