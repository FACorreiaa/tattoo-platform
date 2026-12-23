import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { RulesForm } from "./useRulesForm.ts";

/** What the section is for, and the way to see the form it is about: in a new tab, so that rules not saved yet stay. */
function RulesHeader({ studioSlug }: { studioSlug: string }): ReactElement {
  const params = useMemo(() => ({ slug: studioSlug }), [studioSlug]);
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center justify-between gap-x-4">
        <h2 id="intake-rules-title" className="text-xl font-semibold">
          {m.rules_title()}
        </h2>
        <Link
          to="/$slug/intake"
          params={params}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex min-h-11 items-center font-medium text-primary-text underline underline-offset-4"
        >
          {m.inbox_form_link()} <span className="sr-only">{m.inbox_form_new_tab()}</span>
        </Link>
      </div>
      <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.rules_lead()}</p>
    </div>
  );
}

/** "Guardar regras" and what came of it. A ghost: the page's one primary action saves the studio's profile. */
function RulesSaveBar({ form }: { form: RulesForm }): ReactElement {
  const { formError, isPending, saved, submit } = form;
  return (
    <div className="flex flex-col items-start gap-4">
      <Button isPending={isPending} onPress={submit}>
        {m.rules_save()}
      </Button>
      {formError === undefined ? undefined : <ErrorNote>{formError}</ErrorNote>}
      {saved ? <output className="text-base text-foreground">{m.rules_saved()}</output> : undefined}
    </div>
  );
}

export { RulesHeader, RulesSaveBar };
