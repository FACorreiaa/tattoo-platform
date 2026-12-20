import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { PollEditor } from "./PollEditor.tsx";
import type { Poll } from "./pollQueries.ts";

/** "Nova sondagem": a button that opens the editor in the page; once saved, the poll's own page opens. */
function NewPoll({ studioSlug }: { studioSlug: string }): ReactElement {
  const [creating, setCreating] = useState(false);
  const navigate = useNavigate();
  const start = useCallback(() => {
    setCreating(true);
  }, []);
  const stop = useCallback(() => {
    setCreating(false);
  }, []);
  const saved = useCallback(
    (poll: Poll) => {
      void navigate({ to: "/app/polls/$pollId", params: { pollId: poll.id } });
    },
    [navigate],
  );
  if (!creating) {
    return (
      <Button variant="primary" className="self-start" onPress={start}>
        {m.polls_new()}
      </Button>
    );
  }
  return (
    <section aria-labelledby="poll-new" className="flex flex-col gap-4">
      <h2 id="poll-new" className="text-xl font-semibold">
        {m.poll_editor_title_new()}
      </h2>
      <PollEditor studioSlug={studioSlug} onSaved={saved} onCancel={stop} />
    </section>
  );
}

export { NewPoll };
