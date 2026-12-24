import type { ReactElement } from "react";

import type { StudioPolicies } from "./policyText.ts";
import { shownPolicies } from "./policyText.ts";

interface PolicyTextsProps {
  policies: StudioPolicies;
  /** What to do after a session: only where someone reads about the studio, not about one session. */
  hasAftercare?: boolean;
}

/** Each policy under its title, in the studio's own words. */
function PolicyTexts({ policies, hasAftercare = false }: PolicyTextsProps): ReactElement {
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-6">
      {shownPolicies(policies, hasAftercare).map(([title, text]) => (
        <section key={title} className="flex flex-col gap-1">
          <h3 className="text-base font-semibold">{title}</h3>
          <p className="text-base wrap-anywhere whitespace-pre-line text-muted-foreground">{text}</p>
        </section>
      ))}
    </div>
  );
}

export { PolicyTexts };
