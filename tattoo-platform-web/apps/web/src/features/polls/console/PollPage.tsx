import type { ReactElement } from "react";
import { useCallback } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";

import { PollGate } from "./PollGate.tsx";
import { PollLoader } from "./PollLoader.tsx";

/** `/app/polls/$pollId`, for staff: a draft in the editor, an open poll with its link, a closed one's results. */
function PollPage({ pollId }: { pollId: string }): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.polls_title()} · ${studio.name}`);
  const render = useCallback(
    (active: { slug: string }) => <PollLoader studioSlug={active.slug} pollId={pollId} />,
    [pollId],
  );
  return <PollGate>{render}</PollGate>;
}

export { PollPage };
