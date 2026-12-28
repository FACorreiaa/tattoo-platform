import type { ReactElement } from "react";

import { sizeLabel } from "@/features/intakes/intakeText.ts";
import { formatCents } from "@/lib/euros.ts";
import { SIDE_LABELS, VIEW_LABELS, ZONE_LABELS } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";

import { Fact } from "./Fact.tsx";
import type { AppointmentForm } from "./sessionQueries.ts";
import { startText } from "./sessionText.ts";
import type { OneSession } from "./useSession.ts";

type SentForm = NonNullable<AppointmentForm["form"]>;

function placeText({ placement }: SentForm["details"]): string | undefined {
  return placement === undefined
    ? undefined
    : [ZONE_LABELS[placement.zone](), VIEW_LABELS[placement.view](), SIDE_LABELS[placement.side]()].join(" · ");
}

/** What the client said, only what they did not leave blank, and what they agreed to. */
function FormFacts({ form, agenda }: { form: SentForm; agenda: OneSession["agenda"] }): ReactElement {
  const { details, policyVersion, submittedAt } = form;
  const { idea, budgetCents, widthCm, designNotes } = details;
  return (
    <dl className="divide-y divide-border border-y border-border">
      <Fact label={m.session_form_sent()}>{startText(submittedAt, agenda.timeZone, agenda.today)}</Fact>
      <Fact label={m.session_form_idea()}>{idea}</Fact>
      <Fact label={m.inbox_zone()}>{placeText(details)}</Fact>
      <Fact label={m.inbox_size()}>{widthCm === undefined ? undefined : sizeLabel(widthCm)}</Fact>
      <Fact label={m.session_form_design()}>{designNotes}</Fact>
      <Fact label={m.inbox_budget()}>
        {budgetCents === undefined ? undefined : m.inbox_budget_up_to({ amount: formatCents(budgetCents) })}
      </Fact>
      <Fact label={m.session_form_adult()}>{m.inbox_yes()}</Fact>
      <Fact label={m.session_form_policies()}>{policyVersion === 0 ? undefined : m.session_form_accepted()}</Fact>
    </dl>
  );
}

export { FormFacts };
