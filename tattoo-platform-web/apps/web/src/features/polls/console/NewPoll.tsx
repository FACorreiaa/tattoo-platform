import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";

import { PollEditor } from "./PollEditor.tsx";
import type { Poll } from "./pollQueries.ts";

interface NewPollProps {
  studioSlug: string;
  onCancel: () => void;
}

/** The editor for a new poll; once saved, the poll's own page opens. */
function NewPoll({ studioSlug, onCancel }: NewPollProps): ReactElement {
  const navigate = useNavigate();
  const saved = useCallback(
    (poll: Poll) => {
      void navigate({ to: "/app/polls/$pollId", params: { pollId: poll.id } });
    },
    [navigate],
  );
  return (
    <section aria-labelledby="poll-new" className="flex flex-col gap-4">
      <h2 id="poll-new" className="text-xl font-semibold">
        {m.poll_editor_title_new()}
      </h2>
      <PollEditor studioSlug={studioSlug} onSaved={saved} onCancel={onCancel} />
    </section>
  );
}

export { NewPoll };
