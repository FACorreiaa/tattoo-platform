import type { ReactElement } from "react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { StudioPolicies } from "./policyText.ts";
import { hasPolicies } from "./policyText.ts";
import { PolicyTexts } from "./PolicyTexts.tsx";

/** A 20 px, 1.5 px-stroke chevron in `currentColor`, turned up while the text is open. */
function Chevron(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="transition-transform duration-fast ease-out group-data-[state=open]:rotate-180"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="m5 7.5 5 5 5-5" />
    </svg>
  );
}

interface PoliciesProps {
  policies: StudioPolicies | undefined;
  /** What to do after a session: only where someone reads about the studio, not about one session. */
  hasAftercare?: boolean;
}

/** "Políticas e segurança", folded away until asked for (before a booking they are open: `BookingSummary`). Nothing when it wrote none. */
function Policies({ policies, hasAftercare = false }: PoliciesProps): ReactElement | undefined {
  if (!hasPolicies(policies, hasAftercare)) {
    return undefined;
  }
  return (
    <Collapsible className="flex flex-col items-start gap-4">
      <h2>
        <CollapsibleTrigger asChild>
          <Button className="group">
            {m.offer_policies()}
            <Chevron />
          </Button>
        </CollapsibleTrigger>
      </h2>
      <CollapsibleContent>
        <PolicyTexts policies={policies} hasAftercare={hasAftercare} />
      </CollapsibleContent>
    </Collapsible>
  );
}

export { Policies };
