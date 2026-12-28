import type { BodySide, BodyView, Zone } from "@/lib/intakeTerms.ts";
import { CONTROL, lengthOf } from "@/lib/textRules.ts";
import { parseCents, typedEuros } from "@/lib/typedEuros.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { FormDetails, PublicForm, PublicFormInput } from "./formApi.ts";
import { hasPolicies } from "./policyText.ts";

/** What the client answers, as the controls hold it: text as typed, "" while there is no answer. */
interface FormAnswers {
  adult: "" | "no" | "yes";
  idea: string;
  budget: string;
  view: "" | BodyView;
  zone: "" | Zone;
  side: "" | BodySide;
  width: string;
  design: string;
  /** The version of the policies they accepted: another one is to be accepted again. */
  accepted: number | undefined;
}

/** What is wrong with each answer, in words. */
type FormErrors = { readonly [Answer in keyof FormAnswers]?: string | undefined };

// The API's limits (`internal/features/agenda/form.go`).
const MAX_TEXT = 1000;
const MAX_BUDGET_CENTS = 10_000_000;
const MIN_CM = 1;
const MAX_CM = 200;
/** A comma or a point, whichever the client's keyboard has. */
const CM = /^\d{1,3}(?:[.,]\d)?$/u;

/** The form as it opens: what they sent, or what their request said. Who sent it before said they are of age. */
function answersOf({ details, submittedAt }: PublicForm): FormAnswers {
  const { idea = "", budgetCents, placement, widthCm, designNotes = "" } = details;
  const width = widthCm === undefined ? "" : String(widthCm);
  return {
    adult: submittedAt === undefined ? "" : "yes",
    idea,
    budget: budgetCents === undefined ? "" : typedEuros(budgetCents),
    view: placement?.view ?? "",
    zone: placement?.zone ?? "",
    side: placement?.side ?? "",
    width: getLocale() === "en" ? width : width.replace(".", ","),
    design: designNotes,
    accepted: undefined,
  };
}

/** A text as the API counts and stores it: line breaks as "\n", nothing blank around it. */
function textOf(text: string): string {
  return text.replaceAll(/\r\n?/gu, "\n").trim();
}

function textProblem(typed: string): string | undefined {
  const text = textOf(typed);
  return lengthOf(text) > MAX_TEXT || CONTROL.test(text.replaceAll("\n", "")) ? m.form_text_error() : undefined;
}

/** A width in centimetres as typed, "12,5" or "12.5"; undefined when it is none the API takes. */
function widthOf(typed: string): number | undefined {
  const text = typed.trim();
  const cm = CM.test(text) ? Number(text.replace(",", ".")) : 0;
  return cm >= MIN_CM && cm <= MAX_CM ? cm : undefined;
}

function centsOf(budget: string): number | undefined {
  const cents = parseCents(budget);
  return cents !== undefined && cents <= MAX_BUDGET_CENTS ? cents : undefined;
}

/** `text` when an answer was given and it is no good. */
function when(isWrong: boolean, text: () => string): string | undefined {
  return isWrong ? text() : undefined;
}

/** What stands in the way of sending, by answer; empty when nothing does. Only the policies have to be answered. */
function problemsOf(answers: FormAnswers, form: PublicForm): FormErrors {
  const { idea, budget, view, zone, side, width, design, accepted } = answers;
  // A place is all three or none.
  const hasPlace = view !== "" || zone !== "" || side !== "";
  const all: FormErrors = {
    idea: textProblem(idea),
    budget: when(budget.trim() !== "" && centsOf(budget) === undefined, m.form_budget_error),
    view: when(hasPlace && view === "", m.form_place_error),
    zone: when(hasPlace && zone === "", m.form_place_error),
    side: when(hasPlace && side === "", m.form_place_error),
    width: when(width.trim() !== "" && widthOf(width) === undefined, m.form_width_error),
    design: textProblem(design),
    accepted: when(hasPolicies(form.policies, true) && accepted !== form.policyVersion, m.form_policies_error),
  };
  return Object.fromEntries(Object.entries(all).filter(([, problem]) => problem !== undefined));
}

/** The API's refusals about one answer, on its field. */
const FIELD_REFUSALS: Readonly<Record<string, () => FormErrors>> = {
  invalid_idea: () => ({ idea: m.form_text_error() }),
  invalid_design_notes: () => ({ design: m.form_text_error() }),
  invalid_budget: () => ({ budget: m.form_budget_error() }),
  invalid_size: () => ({ width: m.form_width_error() }),
  invalid_placement: () => ({ zone: m.form_place_error() }),
};

/** The refusals about no single answer. */
const NOTES: Readonly<Record<string, () => string>> = {
  policy_outdated: m.form_error_outdated,
  form_closed: m.form_error_closed,
  appointment_not_found: m.form_error_closed,
  studio_not_found: m.form_error_closed,
  too_many_requests: m.manage_cancel_too_many,
};

function fieldRefusal(code: string): FormErrors | undefined {
  return FIELD_REFUSALS[code]?.();
}

/** The refusal `code` in words, for one about no single answer. Never the API's own message. */
function noteRefusal(code: string): string {
  return (NOTES[code] ?? m.form_error_unknown)();
}

function detailsOf({ idea, budget, view, zone, side, width, design }: FormAnswers): FormDetails {
  const budgetCents = centsOf(budget);
  const widthCm = widthOf(width);
  const [ideaText, designNotes] = [textOf(idea), textOf(design)];
  return {
    ...(ideaText === "" ? {} : { idea: ideaText }),
    ...(budgetCents === undefined ? {} : { budgetCents }),
    ...(view === "" || zone === "" || side === "" ? {} : { placement: { view, zone, side } }),
    ...(widthCm === undefined ? {} : { widthCm }),
    ...(designNotes === "" ? {} : { designNotes }),
  };
}

/** The answers as `sendForm` takes them, of someone who said they are of age. */
function inputOf(answers: FormAnswers, { policyVersion }: PublicForm): PublicFormInput {
  return { adult: true, acknowledgedPolicyVersion: policyVersion, details: detailsOf(answers) };
}

export type { FormAnswers, FormErrors };
export { answersOf, fieldRefusal, inputOf, noteRefusal, problemsOf };
