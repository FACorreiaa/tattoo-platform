import type { components } from "@tp/api-client";
import type { ReactElement } from "react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

type StudioPolicies = components["schemas"]["StudioPolicies"];

/** The policies that say something, each with its title, in the order a visitor needs them. */
function shownPolicies(policies: StudioPolicies, hasAftercare: boolean): [title: string, text: string][] {
  const { deposit, cancellation, minAge, preCare, aftercare } = policies;
  const all: [string, string][] = [
    [m.policy_deposit(), deposit],
    [m.policy_cancellation(), cancellation],
    [m.policy_min_age(), minAge === 0 ? "" : m.offer_min_age({ age: String(minAge) })],
    [m.policy_pre_care(), preCare],
    [m.policy_aftercare(), hasAftercare ? aftercare : ""],
  ];
  return all.filter(([, text]) => text !== "");
}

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
  /** Open from the start, where they are to be read before going on. */
  isOpenAtFirst?: boolean;
}

/** "Políticas e segurança", in the studio's own words. Nothing when it wrote none. */
function Policies({ policies, hasAftercare = false, isOpenAtFirst = false }: PoliciesProps): ReactElement | undefined {
  const shown = policies === undefined ? [] : shownPolicies(policies, hasAftercare);
  if (shown.length === 0) {
    return undefined;
  }
  return (
    <Collapsible defaultOpen={isOpenAtFirst} className="flex flex-col items-start gap-4">
      <h2>
        <CollapsibleTrigger asChild>
          <Button className="group">
            {m.offer_policies()}
            <Chevron />
          </Button>
        </CollapsibleTrigger>
      </h2>
      <CollapsibleContent className="flex max-w-(--container-prose) flex-col gap-6">
        {shown.map(([title, text]) => (
          <section key={title} className="flex flex-col gap-1">
            <h3 className="text-base font-semibold">{title}</h3>
            <p className="text-base wrap-anywhere whitespace-pre-line text-muted-foreground">{text}</p>
          </section>
        ))}
      </CollapsibleContent>
    </Collapsible>
  );
}

export { Policies };
