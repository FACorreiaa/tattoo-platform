import type { ReactElement } from "react";
import { useState } from "react";

import { PollActions } from "./PollActions.tsx";
import { PollEditor } from "./PollEditor.tsx";
import { PollHeader } from "./PollHeader.tsx";
import { PollLink } from "./PollLink.tsx";
import type { Poll } from "./pollQueries.ts";
import { isEditable } from "./pollQueries.ts";
import { PollResultsView } from "./PollResultsView.tsx";

/**
 * One poll by its state: a draft in the editor with "Abrir sondagem"; an open poll with its link, its
 * results and "Fechar sondagem"; a closed poll with its results. Only a draft can be edited, so one with unsaved
 * changes cannot be opened: they would be lost for good.
 */
function PollView({ studioSlug, poll }: { studioSlug: string; poll: Poll }): ReactElement {
  const [isUnsaved, setIsUnsaved] = useState(false);
  return (
    <div className="flex flex-col gap-8">
      <PollHeader poll={poll} />
      {isEditable(poll) ? <PollEditor studioSlug={studioSlug} poll={poll} onUnsavedChange={setIsUnsaved} /> : undefined}
      {/* The key starts it afresh on an edit: why the poll could not be opened may be what is being put right. */}
      <PollActions key={String(isUnsaved)} studioSlug={studioSlug} poll={poll} isUnsaved={isUnsaved} />
      {poll.state === "open" ? <PollLink studioSlug={studioSlug} pollId={poll.id} /> : undefined}
      {poll.state === "draft" ? undefined : <PollResultsView studioSlug={studioSlug} pollId={poll.id} />}
    </div>
  );
}

export { PollView };
