import { formatCents } from "@/lib/euros.ts";
import { SIDE_LABELS, VIEW_LABELS, weekdayLabel, ZONE_LABELS } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import { parseCm } from "./amounts.ts";
import type { IntakeAnswers } from "./answers.ts";
import { BUDGET_UNSURE } from "./answers.ts";
import { budgetOf, ideaOf } from "./checks.ts";
import { SOURCE_LABELS, YES_NO_LABELS } from "./labels.ts";
import type { StepProps } from "./stepProps.ts";
import type { StepId } from "./steps.ts";

interface SummaryRow {
  label: string;
  value: string;
}

interface SummaryContext extends Pick<StepProps, "client"> {
  intake: Pick<StepProps["intake"], "minSessionCents" | "styles">;
}

type Rows = (answers: IntakeAnswers, context: SummaryContext) => readonly SummaryRow[];

function labelOf<Value extends string>(value: "" | Value, labels: Readonly<Record<Value, () => string>>): string {
  return value === "" ? "" : labels[value]();
}

function cm(text: string): string {
  const size = parseCm(text);
  return size === undefined ? "" : new Intl.NumberFormat(getLocale()).format(size);
}

function sizeOf({ widthCm, heightCm }: IntakeAnswers): string {
  const sides = [cm(widthCm), cm(heightCm)].filter((side) => side !== "");
  return sides.length === 0 ? "" : `${sides.join(" × ")} cm`;
}

function budgetText(answers: IntakeAnswers, minSessionCents: number): string {
  const budget = budgetOf(answers, minSessionCents);
  if (budget === undefined) {
    return "";
  }
  return budget === BUDGET_UNSURE ? m.intake_budget_unsure() : m.intake_budget_up_to({ amount: formatCents(budget) });
}

function handleOf(instagram: string): string {
  const handle = instagram.trim().replace(/^@/u, "");
  return handle === "" ? "" : `@${handle}`;
}

function contactRows(answers: IntakeAnswers, client: SummaryContext["client"]): readonly SummaryRow[] {
  if (client !== undefined) {
    return [{ label: m.intake_name_label(), value: client.firstName ?? "" }];
  }
  return [
    { label: m.intake_name_label(), value: answers.name.trim() },
    { label: m.intake_phone_label(), value: answers.phone.trim() },
    { label: m.intake_instagram_label(), value: handleOf(answers.instagram) },
    { label: m.intake_summary_email(), value: answers.email.trim() },
  ];
}

function daysOf({ preferredDays }: IntakeAnswers): string {
  const days = preferredDays.map((day) => weekdayLabel(day, "long"));
  return new Intl.ListFormat(getLocale(), { type: "conjunction" }).format(days);
}

const ROWS: Readonly<Record<StepId, Rows>> = {
  style: ({ styleId }, { intake }) => [
    {
      label: m.intake_summary_style(),
      value: intake.styles.find(({ id }) => id === styleId)?.name ?? m.intake_style_unsure(),
    },
  ],
  idea: (answers) => [
    { label: m.intake_summary_idea(), value: ideaOf(answers.idea) },
    { label: m.intake_summary_cover(), value: labelOf(answers.coverUp, YES_NO_LABELS) },
    { label: m.intake_summary_first(), value: labelOf(answers.firstTattoo, YES_NO_LABELS) },
    { label: m.intake_summary_source(), value: labelOf(answers.source, SOURCE_LABELS) },
    {
      label: m.intake_summary_referrer(),
      value: answers.source === "referral" ? answers.referrerName.trim() : "",
    },
  ],
  placement: ({ view, zone, side }) => [
    { label: m.intake_summary_zone(), value: labelOf(zone, ZONE_LABELS) },
    { label: m.intake_summary_view(), value: labelOf(view, VIEW_LABELS) },
    { label: m.intake_summary_side(), value: labelOf(side, SIDE_LABELS) },
  ],
  size: (answers, { intake }) => [
    { label: m.intake_summary_size(), value: sizeOf(answers) },
    { label: m.intake_summary_budget(), value: budgetText(answers, intake.minSessionCents) },
  ],
  contact: (answers, { client }) => [
    ...contactRows(answers, client),
    { label: m.intake_summary_days(), value: daysOf(answers) },
    { label: m.intake_summary_note(), value: answers.availabilityNote.trim() },
  ],
};

/** What the visitor answered on `step`, in words; an answer left out has no row. */
function summaryRows(step: StepId, answers: IntakeAnswers, context: SummaryContext): readonly SummaryRow[] {
  return ROWS[step](answers, context).filter(({ value }) => value !== "");
}

export type { SummaryContext, SummaryRow };
export { summaryRows };
