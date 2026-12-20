import type { ReactElement } from "react";

import { PollActions } from "./PollActions.tsx";
import { PollEditor } from "./PollEditor.tsx";
import { PollHeader } from "./PollHeader.tsx";
import { PollLink } from "./PollLink.tsx";
import type { Poll } from "./pollQueries.ts";
import { isEditable } from "./pollQueries.ts";
import { PollResultsView } from "./PollResultsView.tsx";

function noop(): undefined {
  return undefined;
}

/**
 * One poll by its state: a draft in the editor with "Abrir sondagem"; an open poll with its link, its
 * results and "Fechar sondagem"; a closed poll with its results. Only a draft can be edited.
 */
function PollView({ studioSlug, poll }: { studioSlug: string; poll: Poll }): ReactElement {
  return (
    <div className="flex flex-col gap-8">
      <PollHeader poll={poll} />
      {isEditable(poll) ? <PollEditor studioSlug={studioSlug} poll={poll} onSaved={noop} /> : undefined}
      <PollActions studioSlug={studioSlug} poll={poll} />
      {poll.state === "open" ? <PollLink studioSlug={studioSlug} pollId={poll.id} /> : undefined}
      {poll.state === "draft" ? undefined : <PollResultsView studioSlug={studioSlug} pollId={poll.id} />}
    </div>
  );
}

export { PollView };
