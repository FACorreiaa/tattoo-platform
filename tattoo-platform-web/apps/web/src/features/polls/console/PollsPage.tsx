import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { NewPoll } from "./NewPoll.tsx";
import { PollGate } from "./PollGate.tsx";
import { PollList } from "./PollList.tsx";

function renderPolls(studio: { slug: string }): ReactElement {
  return (
    <section aria-labelledby="polls-title" className="flex flex-col gap-8">
      <div className="flex max-w-(--container-prose) flex-col gap-2">
        <h1 id="polls-title" className={CONSOLE_TITLE}>
          {m.polls_title()}
        </h1>
        <p className="text-base text-muted-foreground">{m.polls_lead()}</p>
      </div>
      <NewPoll studioSlug={studio.slug} />
      <PollList studioSlug={studio.slug} />
    </section>
  );
}

/** `/app/polls`, for staff: the polls, newest first, and "Nova sondagem". */
function PollsPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.polls_title()} · ${studio.name}`);
  return <PollGate>{renderPolls}</PollGate>;
}

export { PollsPage };
