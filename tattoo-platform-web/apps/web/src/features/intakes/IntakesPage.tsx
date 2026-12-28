import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { ErasedNote } from "./ErasedNote.tsx";
import { IntakeList } from "./IntakeList.tsx";

/** `/app/intakes`: the studio's tattoo requests, or those sent to the guest who looks. */
function IntakesPage(): ReactElement {
  const { studio } = useActiveSession();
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

export { IntakesPage };
