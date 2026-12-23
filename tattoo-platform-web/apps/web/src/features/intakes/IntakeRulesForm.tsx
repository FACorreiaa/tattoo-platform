import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { styleGroupsQuery } from "@/features/styles/groupsQueries.ts";
import { m } from "@/paraglide/messages.js";

import { LoadFailed } from "./LoadFailed.tsx";
import { RulesEditor } from "./RulesEditor.tsx";
import { RulesHeader } from "./RulesFrame.tsx";
import { rulesQuery } from "./rulesQueries.ts";

/** The form once both the rules and the catalogue are here: a save replaces every rule, so not a moment before. */
function RulesLoader({ studioSlug }: { studioSlug: string }): ReactElement {
  const rules = useQuery(rulesQuery(studioSlug));
  const catalogue = useQuery(styleGroupsQuery(studioSlug));
  const error = rules.error ?? catalogue.error;
  useRecheckWhenLost(error);
  const { refetch: refetchRules } = rules;
  const { refetch: refetchCatalogue } = catalogue;
  const missesRules = rules.data === undefined;
  const missesCatalogue = catalogue.data === undefined;
  const retry = useCallback(() => {
    if (missesRules) {
      void refetchRules();
    }
    if (missesCatalogue) {
      void refetchCatalogue();
    }
  }, [missesCatalogue, missesRules, refetchCatalogue, refetchRules]);
  if (rules.data !== undefined && catalogue.data !== undefined) {
    return <RulesEditor studioSlug={studioSlug} rules={rules.data} catalogue={catalogue.data} />;
  }
  if (error !== null) {
    return <LoadFailed error={error} failed={m.rules_failed} onRetry={retry} />;
  }
  return <output className="text-base text-muted-foreground">{m.common_loading()}</output>;
}

/** The owner's rules for the public intake: what the studio does not do, and what its form says in its own way. */
function IntakeRulesForm({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <section
      aria-labelledby="intake-rules-title"
      className="flex max-w-(--container-prose) flex-col gap-8 border-t border-border pt-8"
    >
      <RulesHeader studioSlug={studioSlug} />
      <RulesLoader studioSlug={studioSlug} />
    </section>
  );
}

export { IntakeRulesForm };
