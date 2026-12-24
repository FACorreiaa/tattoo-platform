import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { NewPoll } from "./NewPoll.tsx";
import { PollGate } from "./PollGate.tsx";
import { PollList } from "./PollList.tsx";

/** The title with "Nova sondagem" beside it, which opens the editor in the page, then the polls. */
function Polls({ studioSlug }: { studioSlug: string }): ReactElement {
  const [creating, setCreating] = useState(false);
  const start = useCallback(() => {
    setCreating(true);
  }, []);
  const stop = useCallback(() => {
    setCreating(false);
  }, []);
  return (
    <section aria-labelledby="polls-title" className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 id="polls-title" className={CONSOLE_TITLE}>
          {m.polls_title()}
        </h1>
        {creating ? undefined : (
          <Button variant="primary" onPress={start}>
            {m.polls_new()}
          </Button>
        )}
      </div>
      {creating ? <NewPoll studioSlug={studioSlug} onCancel={stop} /> : undefined}
      <PollList studioSlug={studioSlug} />
    </section>
  );
}

function renderPolls(studio: { slug: string }): ReactElement {
  return <Polls studioSlug={studio.slug} />;
}

/** `/app/polls`, for staff: the polls, newest first, and "Nova sondagem". */
function PollsPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.polls_title()} · ${studio.name}`);
  return <PollGate>{renderPolls}</PollGate>;
}

export { PollsPage };
