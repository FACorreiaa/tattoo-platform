import { formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";

import { chosenCents, parseCm, parseEuros } from "./amounts.ts";
import type { IntakeAnswers } from "./answers.ts";
import { BUDGET_MORE, BUDGET_UNSURE } from "./answers.ts";
import type { PhoneCountry } from "./contact.ts";
import { isEmail, isInstagram, isPhone } from "./contact.ts";
import type { StepId } from "./steps.ts";
import { zonesOf } from "./zones.ts";

// The API's own rules for a submit (`intake.checkIntake`), so that a visitor meets them on the step they are
// about. The API judges again: what it refuses all the same is in `submission.ts`.

/** What stands in the way of a step, by the answer it is about, in words. */
type FieldErrors = { readonly [Answer in keyof IntakeAnswers]?: string | undefined };

interface CheckContext {
  /** The studio's minimum session; 0 for none. */
  minSessionCents: number;
  /** The visitor is a client the studio knows, so there are no contact details to ask for. */
  known: boolean;
  /** Whose numbers need no code; undefined when every number does. */
  phoneCountry?: PhoneCountry | undefined;
}

const MAX_IDEA = 1000;
const MAX_NAME = 80;
const MAX_NOTE = 200;
const CONTROL = /\p{Cc}/u;

/** A text as the API counts and stores it: line breaks as "\n", nothing blank around it. */
function ideaOf(text: string): string {
  return text.replaceAll(/\r\n?/gu, "\n").trim();
}

/** How many characters `text` has, as the API counts them: an emoji is one. */
function lengthOf(text: string): number {
  return text.match(/./gsu)?.length ?? 0;
}

/** One line of 1 to `max` characters, none of them invisible. */
function fits(text: string, max: number): boolean {
  const line = text.trim();
  return line !== "" && lengthOf(line) <= max && !CONTROL.test(line);
}

type BudgetAnswer = Pick<IntakeAnswers, "budget" | "budgetEuros">;

/** The amount the visitor chose or typed, in cents; undefined when there is none. */
function amountOf({ budget, budgetEuros }: BudgetAnswer): number | undefined {
  return budget === BUDGET_MORE ? parseEuros(budgetEuros) : chosenCents(budget);
}

/**
 * The most the visitor would spend: cents, `BUDGET_UNSURE`, or undefined while there is no usable answer. The
 * amount of a chip the studio no longer offers still counts: the API takes any from the minimum up.
 */
function budgetOf(answer: BudgetAnswer, minSessionCents: number): number | typeof BUDGET_UNSURE | undefined {
  if (answer.budget === BUDGET_UNSURE) {
    return BUDGET_UNSURE;
  }
  const cents = amountOf(answer);
  return cents !== undefined && cents >= minSessionCents ? cents : undefined;
}

function ideaProblem(text: string): string | undefined {
  const idea = ideaOf(text);
  if (idea === "") {
    return m.intake_idea_error();
  }
  const count = lengthOf(idea);
  if (count > MAX_IDEA) {
    return m.intake_idea_error_long({ max: String(MAX_IDEA), count: String(count) });
  }
  return CONTROL.test(idea.replaceAll("\n", "")) ? m.intake_idea_error_characters() : undefined;
}

/** What is wrong with a budget that does not count: no amount, which `missing` says, or one under the minimum. */
function budgetProblem(answer: BudgetAnswer, minSessionCents: number, missing: () => string): string {
  return amountOf(answer) === undefined ? missing() : m.intake_euros_below({ amount: formatCents(minSessionCents) });
}

type Check = (answers: IntakeAnswers, context: CheckContext) => FieldErrors;

/** `text` when `isWrong`, so that a check is one line per answer. */
function when(isWrong: boolean, text: () => string): string | undefined {
  return isWrong ? text() : undefined;
}

const CHECKS: Readonly<Record<StepId, Check>> = {
  // "Ainda não sei" is an answer too.
  style: () => ({}),
  idea: (answers) => ({
    source: when(answers.source === "", m.intake_source_error),
    referrerName: when(
      answers.source === "referral" && answers.referrerName.trim() !== "" && !fits(answers.referrerName, MAX_NAME),
      m.intake_referrer_error,
    ),
    coverUp: when(answers.coverUp === "", m.intake_cover_error),
    idea: ideaProblem(answers.idea),
  }),
  placement: ({ view, zone, side }) => ({
    view: when(view === "", m.intake_view_error),
    zone: when(!zonesOf(view).some((shown) => shown === zone), m.intake_zone_error),
    side: when(side === "", m.intake_side_error),
  }),
  size: (answers, { minSessionCents }) => {
    const unanswered = budgetOf(answers, minSessionCents) === undefined;
    const typed = answers.budget === BUDGET_MORE;
    return {
      widthCm: when(parseCm(answers.widthCm) === undefined, m.intake_size_error),
      heightCm: when(answers.heightCm.trim() !== "" && parseCm(answers.heightCm) === undefined, m.intake_size_error),
      minimumSeen: when(minSessionCents > 0 && answers.minimumSeen !== minSessionCents, m.intake_minimum_error),
      budget: when(unanswered && !typed, () => budgetProblem(answers, minSessionCents, m.intake_budget_error)),
      budgetEuros: when(unanswered && typed, () => budgetProblem(answers, minSessionCents, m.intake_euros_error)),
    };
  },
  contact: (answers, { known, phoneCountry }) => {
    const { phone, instagram, email, availabilityNote } = answers;
    const note = when(availabilityNote.trim() !== "" && !fits(availabilityNote, MAX_NOTE), m.intake_note_error);
    if (known) {
      return { availabilityNote: note };
    }
    const noPhone = phone.trim() === "";
    const noInstagram = instagram.trim() === "";
    return {
      name: when(!fits(answers.name, MAX_NAME), m.intake_name_error),
      phone: noPhone
        ? when(noInstagram, m.intake_reach_error)
        : when(!isPhone(phone, phoneCountry), m.intake_phone_error),
      instagram: when(!noInstagram && !isInstagram(instagram), m.intake_instagram_error),
      email: when(email.trim() !== "" && !isEmail(email), m.intake_email_error),
      availabilityNote: note,
    };
  },
};

/** What stands in the way of `step`, only the answers that do; empty when it is done. */
function problemsOf(step: StepId, answers: IntakeAnswers, context: CheckContext): FieldErrors {
  const checked = Object.entries(CHECKS[step](answers, context));
  return Object.fromEntries(checked.filter(([, problem]) => problem !== undefined));
}

export type { CheckContext, FieldErrors };
export { budgetOf, ideaOf, lengthOf, MAX_IDEA, problemsOf };
