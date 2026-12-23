import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { CENTS_PER_EURO, formatCents } from "@/lib/euros.ts";
import type { Zone } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { IntakeRules, IntakeRulesInput } from "./rulesQueries.ts";

// The API's limits (`internal/features/intake/rules.go`), checked here so that a message is on its field at once.
const MAX_MINIMUM_CENTS = 1_000_000;
const MAX_BUDGET_CENTS = 10_000_000;
const MAX_REPLY_DAYS = 30;
const MAX_PRIVACY_TEXT = 5000;
const MIN_BUDGETS = 2;
/** The fields the form has for amounts, and the most the API takes. */
const BUDGET_FIELDS = 4;

/** The rules as they are typed. */
interface RulesDraft {
  excludedStyleIds: readonly string[];
  excludedZones: readonly Zone[];
  acceptsCoverUps: boolean;
  minimum: string;
  replyDays: string;
  /** One per field, "" for a blank one. */
  budgets: readonly string[];
  privacyText: string;
}

/** What is wrong, by field. `budget` is one amount, `budgets` all of them together. */
interface RulesErrors {
  styles?: string;
  zones?: string;
  minimum?: string;
  replyDays?: string;
  budget?: { index: number; message: string };
  budgets?: string;
  privacyText?: string;
}

const AMOUNT = /^(?<euros>0|[1-9]\d{0,6})(?:[.,](?<cents>\d{2}))?$/u;
const DAYS = /^[1-9]\d?$/u;
/** Anything that shows: not a space, nor a zero-width character or a mark on nothing. */
const VISIBLE = /[^\s\p{Cf}\p{M}]/u;

/**
 * Euros as typed, in cents: "80", "80,50" or "80.50". Anything else is undefined rather than a guess ("1.250" is a
 * thousand to some and one euro to others). Read as two whole numbers, so nothing is rounded.
 */
function parseCents(text: string): number | undefined {
  const groups = AMOUNT.exec(text.trim())?.groups;
  if (groups === undefined) {
    return undefined;
  }
  return Number(groups["euros"]) * CENTS_PER_EURO + Number(groups["cents"] ?? "0");
}

/** `cents` as the owner would type them. */
function typedEuros(cents: number): string {
  const rest = cents % CENTS_PER_EURO;
  const euros = String((cents - rest) / CENTS_PER_EURO);
  const mark = getLocale() === "en" ? "." : ",";
  return rest === 0 ? euros : `${euros}${mark}${String(rest).padStart(2, "0")}`;
}

/** The form for the rules the API has. */
function draftOf(rules: IntakeRules): RulesDraft {
  const { budgetOptionsCents, minSessionCents, replyDays } = rules;
  return {
    excludedStyleIds: rules.excludedStyleIds,
    excludedZones: rules.excludedZones,
    acceptsCoverUps: rules.acceptsCoverUps,
    minimum: minSessionCents === 0 ? "" : typedEuros(minSessionCents),
    replyDays: replyDays === undefined ? "" : String(replyDays),
    budgets: Array.from({ length: BUDGET_FIELDS }, (_unused, index) => {
      const cents = budgetOptionsCents[index];
      return cents === undefined ? "" : typedEuros(cents);
    }),
    privacyText: rules.privacyText ?? "",
  };
}

function isBlank(text: string): boolean {
  return text.trim() === "";
}

/** The minimum in cents, 0 for a blank field; undefined for what is not an amount the API takes. */
function minimumOf(text: string): number | undefined {
  const cents = isBlank(text) ? 0 : parseCents(text);
  return cents !== undefined && cents <= MAX_MINIMUM_CENTS ? cents : undefined;
}

/** What is wrong with one amount, given the one before it. */
function amountError(cents: number | undefined, minimum: number, before: number | undefined): string | undefined {
  if (cents === undefined || cents > MAX_BUDGET_CENTS) {
    return m.rules_error_minimum({ max: formatCents(MAX_BUDGET_CENTS) });
  }
  if (cents === 0) {
    return m.rules_error_budget_zero();
  }
  if (cents < minimum) {
    return m.rules_error_budget_low({ amount: formatCents(minimum) });
  }
  return before !== undefined && cents <= before ? m.rules_error_budget_order() : undefined;
}

/** The blank field to fill when there is one amount alone: the next one, or the first when it is in the last. */
function fieldToFill(budgets: readonly string[]): number {
  const filled = budgets.findIndex((text) => !isBlank(text));
  return filled + 1 < budgets.length ? filled + 1 : 0;
}

/** The amounts in cents, without the blank fields between them; or the first field at fault. */
function checkBudgets(budgets: readonly string[], minimum: number): { cents: number[]; error?: RulesErrors["budget"] } {
  const amounts: number[] = [];
  for (const [index, text] of budgets.entries()) {
    if (!isBlank(text)) {
      const cents = parseCents(text);
      const message = amountError(cents, minimum, amounts.at(-1));
      if (cents === undefined || message !== undefined) {
        return { cents: [], error: { index, message: message ?? "" } };
      }
      amounts.push(cents);
    }
  }
  return amounts.length > 0 && amounts.length < MIN_BUDGETS
    ? { cents: [], error: { index: fieldToFill(budgets), message: m.rules_error_budget_two() } }
    : { cents: amounts };
}

function checkReplyDays(text: string): string | undefined {
  const days = text.trim();
  return days === "" || (DAYS.test(days) && Number(days) <= MAX_REPLY_DAYS) ? undefined : m.rules_error_reply_days();
}

/** What is wrong with the draft, and, when nothing is, every rule as the API takes them. */
function checkRules(draft: RulesDraft): { errors: RulesErrors; input?: IntakeRulesInput } {
  const minimum = minimumOf(draft.minimum);
  // Against a minimum that cannot be read, only the amounts themselves are judged.
  const budgets = checkBudgets(draft.budgets, minimum ?? 0);
  const replyDays = checkReplyDays(draft.replyDays);
  const tooLong = characterCount(draft.privacyText.trim()) > MAX_PRIVACY_TEXT;
  const errors: RulesErrors = {
    ...(minimum === undefined ? { minimum: m.rules_error_minimum({ max: formatCents(MAX_MINIMUM_CENTS) }) } : {}),
    ...(replyDays === undefined ? {} : { replyDays }),
    ...(budgets.error === undefined ? {} : { budget: budgets.error }),
    ...(tooLong ? { privacyText: m.rules_error_privacy() } : {}),
  };
  if (Object.keys(errors).length > 0) {
    return { errors };
  }
  return {
    errors,
    input: {
      excludedStyleIds: [...draft.excludedStyleIds],
      excludedZones: [...draft.excludedZones],
      acceptsCoverUps: draft.acceptsCoverUps,
      minSessionCents: minimum ?? 0,
      budgetOptionsCents: budgets.cents,
      ...(isBlank(draft.replyDays) ? {} : { replyDays: Number(draft.replyDays.trim()) }),
      ...(VISIBLE.test(draft.privacyText) ? { privacyText: draft.privacyText } : {}),
    },
  };
}

/** The refusals of `PUT /intake/rules` that are about a field, in words, on that field. */
function errorsOfCode(code: string | undefined): RulesErrors | undefined {
  switch (code ?? "") {
    case "invalid_style": {
      return { styles: m.rules_error_styles() };
    }
    case "invalid_zone": {
      return { zones: m.rules_error_zones() };
    }
    case "invalid_minimum": {
      return { minimum: m.rules_error_minimum({ max: formatCents(MAX_MINIMUM_CENTS) }) };
    }
    case "invalid_reply_days": {
      return { replyDays: m.rules_error_reply_days() };
    }
    case "invalid_budget_options": {
      return { budgets: m.rules_error_budgets() };
    }
    case "invalid_privacy_text": {
      return { privacyText: m.rules_error_privacy() };
    }
    default: {
      return undefined;
    }
  }
}

export type { RulesDraft, RulesErrors };
export { checkRules, draftOf, errorsOfCode, MAX_PRIVACY_TEXT, minimumOf, parseCents };
