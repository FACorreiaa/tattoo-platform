import type { ReactElement, ReactNode } from "react";

import { atHandle, SOURCE_LABELS } from "@/features/clients/clientQueries.ts";
import { formatCents } from "@/lib/euros.ts";
import { SIDE_LABELS, VIEW_LABELS, weekdayLabel, ZONE_LABELS } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";

import type { Intake } from "./intakeQueries.ts";
import { sizeLabel } from "./intakeText.ts";

/** A label and what the visitor gave for it; undefined leaves the line out. */
type Line = readonly [label: string, value: ReactNode];

/** The lines that have a value, under a heading; no heading over nothing. */
function Lines({ id, title, lines }: { id: string; title: string; lines: readonly Line[] }): ReactElement | undefined {
  const given = lines.filter(([, value]) => value !== undefined);
  if (given.length === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <h2 id={id} className="text-xl font-semibold">
        {title}
      </h2>
      <dl className="divide-y divide-border border-y border-border">
        {given.map(([label, value]) => (
          <div key={label} className="flex flex-col gap-1 py-3 sm:grid sm:grid-cols-3 sm:gap-6">
            <dt className="text-sm font-medium text-muted-foreground">{label}</dt>
            <dd className="text-base wrap-anywhere text-foreground sm:col-span-2">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

/** As the visitor gave them. A lead sent as a known client has none: their client's page does. */
function contactLines({ phone, instagram, email }: Intake): readonly Line[] {
  return [
    [m.client_phone_label(), phone],
    [m.client_instagram_label(), instagram === undefined ? undefined : atHandle(instagram)],
    [m.client_email_label(), email],
  ];
}

/** "Até 150 €", or that they do not know yet, and that they saw the studio's minimum when they had to. */
function Budget({ intake }: { intake: Intake }): ReactElement {
  const { budgetMaxCents, budgetAcknowledged } = intake;
  return (
    <>
      <span className="block">
        {budgetMaxCents === undefined
          ? m.inbox_budget_unsure()
          : m.inbox_budget_up_to({ amount: formatCents(budgetMaxCents) })}
      </span>
      {budgetAcknowledged ? (
        <span className="block text-sm text-muted-foreground">{m.inbox_budget_seen()}</span>
      ) : undefined}
    </>
  );
}

function detailLines(intake: Intake): readonly Line[] {
  const { availabilityNote, coverUp, firstTattoo, placement, preferredDays, referrerName, source, styleName } = intake;
  const { side, view, zone } = placement;
  const first = firstTattoo === true ? m.inbox_yes() : m.inbox_first_no();
  return [
    [m.inbox_artist(), intake.artistName],
    [m.inbox_zone(), [ZONE_LABELS[zone](), VIEW_LABELS[view](), SIDE_LABELS[side]()].join(" · ")],
    [m.inbox_size(), sizeLabel(intake.widthCm, intake.heightCm)],
    [m.inbox_style(), styleName],
    [m.inbox_first(), firstTattoo === undefined ? undefined : first],
    [m.inbox_cover(), coverUp ? m.inbox_yes() : m.inbox_no()],
    [m.inbox_budget(), <Budget key="budget" intake={intake} />],
    [
      m.inbox_days(),
      preferredDays.length === 0 ? undefined : preferredDays.map((day) => weekdayLabel(day, "long")).join(", "),
    ],
    [m.inbox_availability(), availabilityNote],
    [m.client_source_label(), source === undefined ? undefined : SOURCE_LABELS[source]()],
    [m.inbox_referrer(), referrerName],
  ];
}

/** How to reach the visitor, and what they asked for: only what they gave. */
function IntakeFacts({ intake }: { intake: Intake }): ReactElement {
  return (
    <div className="flex flex-col gap-8">
      <Lines id="intake-contacts" title={m.inbox_contacts_title()} lines={contactLines(intake)} />
      <Lines id="intake-details" title={m.inbox_details_title()} lines={detailLines(intake)} />
    </div>
  );
}

export { IntakeFacts };
