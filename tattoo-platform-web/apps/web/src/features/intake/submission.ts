import { formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import { parseCm } from "./amounts.ts";
import type { IntakeAnswers } from "./answers.ts";
import { BUDGET_UNSURE } from "./answers.ts";
import type { FieldErrors } from "./checks.ts";
import { budgetOf, ideaOf } from "./checks.ts";
import type { PublicIntake } from "./decline.ts";
import type { SubmitIntake } from "./intakeApi.ts";
import type { ScreenId, StepId } from "./steps.ts";

interface SubmissionContext {
  /** The styles the studio offers; with none there is no style to send. */
  styles: PublicIntake["styles"];
  /** The media ids of the images that are in. */
  references: readonly string[];
  /** The lead goes to the client of the visitor's personal link, with no contact details. */
  known: boolean;
  minSessionCents: number;
}

/** Where a refused submit sends the visitor, and what to say there. */
interface Refusal {
  screen: ScreenId;
  errors: FieldErrors;
  /** For a refusal about no single answer. */
  note?: string | undefined;
}

const CONTACT_FIELDS = ["name", "phone", "instagram", "email"] as const;

/** The contact details typed, without the empty ones. */
function contactOf({ name, phone, instagram, email }: IntakeAnswers): Partial<SubmitIntake> {
  const typed = { name, phone, instagram, email };
  const kept: Partial<SubmitIntake> = {};
  for (const field of CONTACT_FIELDS) {
    const text = typed[field].trim();
    if (text !== "") {
      kept[field] = text;
    }
  }
  return kept;
}

/**
 * The answers as `submitIntake` takes them; undefined while a required one is missing, which `problemsOf`
 * has already said on its step.
 */
function submissionOf(answers: IntakeAnswers, context: SubmissionContext): SubmitIntake | undefined {
  const { source, view, zone, side, firstTattoo } = answers;
  const { references, known, styles, minSessionCents } = context;
  const widthCm = parseCm(answers.widthCm);
  if (source === "" || view === "" || zone === "" || side === "" || widthCm === undefined) {
    return undefined;
  }
  const referrerName = source === "referral" ? answers.referrerName.trim() : "";
  const heightCm = parseCm(answers.heightCm);
  const budgetMaxCents = budgetOf(answers, minSessionCents);
  const availabilityNote = answers.availabilityNote.trim();
  return {
    ...(answers.styleId === "" || styles.length === 0 ? {} : { styleId: answers.styleId }),
    source,
    ...(referrerName === "" ? {} : { referrerName }),
    ...(firstTattoo === "" ? {} : { firstTattoo: firstTattoo === "yes" }),
    coverUp: answers.coverUp === "yes",
    idea: ideaOf(answers.idea),
    placement: { view, zone, side },
    widthCm,
    ...(heightCm === undefined ? {} : { heightCm }),
    referenceMediaIds: [...references],
    ...(budgetMaxCents === undefined || budgetMaxCents === BUDGET_UNSURE ? {} : { budgetMaxCents }),
    budgetAcknowledged: minSessionCents > 0 && answers.minimumSeen === minSessionCents,
    asKnownClient: known,
    ...(known ? {} : contactOf(answers)),
    preferredDays: [...answers.preferredDays],
    ...(availabilityNote === "" ? {} : { availabilityNote }),
    locale: getLocale(),
    mode: "form",
  };
}

interface FieldRefusal {
  step: StepId;
  field: keyof IntakeAnswers;
  text: (minSessionCents: number) => string;
}

/** The API's refusals about one answer: its step, its field, and what to say on it. */
const FIELD_REFUSALS: Readonly<Record<string, FieldRefusal>> = {
  invalid_style: { step: "style", field: "stylePick", text: () => m.intake_style_gone() },
  invalid_idea: { step: "idea", field: "idea", text: () => m.intake_idea_error() },
  invalid_placement: { step: "placement", field: "zone", text: () => m.intake_zone_error() },
  invalid_size: { step: "size", field: "widthCm", text: () => m.intake_size_error() },
  invalid_budget: { step: "size", field: "budget", text: () => m.intake_budget_error() },
  declined_below_minimum: {
    step: "size",
    field: "budget",
    text: (minSessionCents) => m.intake_declined_below_minimum({ amount: formatCents(minSessionCents) }),
  },
  minimum_not_acknowledged: { step: "size", field: "minimumSeen", text: () => m.intake_minimum_error() },
  invalid_name: { step: "contact", field: "name", text: () => m.intake_name_error() },
  invalid_phone: { step: "contact", field: "phone", text: () => m.intake_phone_error() },
  invalid_instagram: { step: "contact", field: "instagram", text: () => m.intake_instagram_error() },
  invalid_email: { step: "contact", field: "email", text: () => m.intake_email_error() },
  contact_required: { step: "contact", field: "phone", text: () => m.intake_reach_error() },
};

/** The refusals about no single answer, said on the summary. */
const NOTES: Readonly<Record<string, () => string>> = {
  // The rules were asked for again, so the next request goes to the studio, and the page says so.
  invalid_artist: () => m.intake_guest_gone(),
  invalid_request: () => m.intake_error_request(),
  too_many_intakes: () => m.intake_error_too_many(),
  too_many_sessions: () => m.intake_error_too_many(),
};

/** Where the API's `code` sends the visitor, and what it says there. Never the API's own message. */
function refusalOf(code: string, minSessionCents: number): Refusal {
  const about = FIELD_REFUSALS[code];
  if (about !== undefined) {
    return { screen: about.step, errors: { [about.field]: about.text(minSessionCents) } };
  }
  return { screen: "summary", errors: {}, note: (NOTES[code] ?? m.intake_error_failed)() };
}

export type { Refusal, SubmissionContext };
export { refusalOf, submissionOf };
