import { weekdayLabel } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { IntakeAnswers } from "./answers.ts";
import { dialled } from "./contact.ts";
import type { SummaryContext, SummaryRow } from "./summaryRows.ts";

function handleOf(instagram: string): string {
  const handle = instagram.trim().replace(/^@/u, "");
  return handle === "" ? "" : `@${handle}`;
}

/** How to reach the visitor: the studio knows a client by their name. */
function reachRows(answers: IntakeAnswers, { client, intake }: SummaryContext): readonly SummaryRow[] {
  if (client !== undefined) {
    return [{ label: m.intake_name_label(), value: client.firstName ?? "" }];
  }
  return [
    { label: m.intake_name_label(), value: answers.name.trim() },
    { label: m.intake_phone_label(), value: dialled(answers.phone, intake.phoneCountry) },
    { label: m.intake_instagram_label(), value: handleOf(answers.instagram) },
    { label: m.intake_summary_email(), value: answers.email.trim() },
  ];
}

function daysOf({ preferredDays }: IntakeAnswers): string {
  const days = preferredDays.map((day) => weekdayLabel(day, "long"));
  return new Intl.ListFormat(getLocale(), { type: "conjunction" }).format(days);
}

/** The contact step's answers, in words: the phone with the code it will be stored with. */
function contactRows(answers: IntakeAnswers, context: SummaryContext): readonly SummaryRow[] {
  return [
    ...reachRows(answers, context),
    { label: m.intake_summary_days(), value: daysOf(answers) },
    { label: m.intake_summary_note(), value: answers.availabilityNote.trim() },
  ];
}

export { contactRows };
