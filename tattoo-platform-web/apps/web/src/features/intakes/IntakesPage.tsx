import type { ReactElement } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { ErasedNote } from "./ErasedNote.tsx";
import { IntakeGate } from "./IntakeGate.tsx";
import { IntakeList } from "./IntakeList.tsx";

function Inbox({ studio }: { studio: ActiveSession["studio"] }): ReactElement {
  useDocumentTitle(`${m.nav_intakes()} · ${studio.name}`);
  return (
    <section aria-labelledby="intakes-title" className="flex flex-col gap-8">
      <h1 id="intakes-title" className={CONSOLE_TITLE}>
        {m.nav_intakes()}
      </h1>
      <ErasedNote />
      <IntakeList studioSlug={studio.slug} />
    </section>
  );
}

function renderInbox(studio: ActiveSession["studio"]): ReactElement {
  return <Inbox studio={studio} />;
}

/** `/app/intakes`, staff only: the studio's tattoo requests. */
function IntakesPage(): ReactElement {
  return <IntakeGate>{renderInbox}</IntakeGate>;
}

export { IntakesPage };
