import type { ReactElement } from "react";
import { useCallback } from "react";

import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { budgetSteps, formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { RuleSet } from "./CheckboxSet.tsx";
import type { RulesDraft, RulesErrors } from "./rulesForm.ts";
import { MAX_PRIVACY_TEXT, minimumOf } from "./rulesForm.ts";

const PRIVACY_ROWS = 10;

interface RulesFieldsProps {
  draft: RulesDraft;
  errors: RulesErrors;
  onChange: (change: Partial<RulesDraft>) => void;
}

/** Cover-ups, the smallest session and how soon the studio answers. */
function SessionRules({ draft, errors, onChange }: RulesFieldsProps): ReactElement {
  const coverUps = useCallback(
    (acceptsCoverUps: boolean) => {
      onChange({ acceptsCoverUps });
    },
    [onChange],
  );
  const minimum = useCallback(
    (text: string) => {
      onChange({ minimum: text });
    },
    [onChange],
  );
  const replyDays = useCallback(
    (text: string) => {
      onChange({ replyDays: text });
    },
    [onChange],
  );
  return (
    <div className="flex flex-col gap-4">
      <div>
        <Checkbox label={m.rules_cover_ups()} isSelected={draft.acceptsCoverUps} onChange={coverUps} />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={m.rules_minimum()}
          description={m.rules_minimum_hint()}
          inputMode="decimal"
          autoComplete="off"
          value={draft.minimum}
          onChange={minimum}
          error={errors.minimum}
        />
        <TextField
          label={m.rules_reply_days()}
          description={m.rules_reply_days_hint()}
          inputMode="numeric"
          autoComplete="off"
          value={draft.replyDays}
          onChange={replyDays}
          error={errors.replyDays}
        />
      </div>
    </div>
  );
}

interface BudgetFieldProps {
  index: number;
  value: string;
  error: string | undefined;
  onType: (index: number, text: string) => void;
}

function BudgetField({ index, value, error, onType }: BudgetFieldProps): ReactElement {
  const type = useCallback(
    (text: string) => {
      onType(index, text);
    },
    [index, onType],
  );
  return (
    <TextField
      label={m.rules_budget({ number: String(index + 1) })}
      inputMode="decimal"
      autoComplete="off"
      value={value}
      onChange={type}
      error={error}
    />
  );
}

/** The amounts of the form's standard buttons for the minimum as typed now, or for none while it cannot be read. */
function standardHint(minimum: string): string {
  const [first = "", second = "", third = ""] = budgetSteps(minimumOf(minimum) ?? 0, []).map((cents) =>
    formatCents(cents),
  );
  return m.rules_budgets_standard({ first, second, third });
}

/** The budgets the visitor chooses from: the studio's own, or the form's when every field is blank. */
function BudgetRules({ draft, errors, onChange }: RulesFieldsProps): ReactElement {
  const { budgets, minimum } = draft;
  const { budget } = errors;
  const type = useCallback(
    (index: number, text: string) => {
      onChange({ budgets: budgets.map((value, at) => (at === index ? text : value)) });
    },
    [budgets, onChange],
  );
  return (
    <RuleSet legend={m.rules_budgets()} error={errors.budgets}>
      <p className="text-sm text-muted-foreground">{m.rules_budgets_hint()}</p>
      <p className="text-sm text-muted-foreground">{standardHint(minimum)}</p>
      <div className="grid grid-cols-2 gap-4 pt-2 lg:grid-cols-4">
        {budgets.map((value, index) => (
          <BudgetField
            // oxlint-disable-next-line react/no-array-index-key -- the fields are fixed: the index is which one it is
            key={index}
            index={index}
            value={value}
            error={budget?.index === index ? budget.message : undefined}
            onType={type}
          />
        ))}
      </div>
    </RuleSet>
  );
}

/** The studio's own words on what it keeps, with the count towards the limit as the API counts. */
function PrivacyRule({ draft, errors, onChange }: RulesFieldsProps): ReactElement {
  const { privacyText } = draft;
  const type = useCallback(
    (text: string) => {
      onChange({ privacyText: text });
    },
    [onChange],
  );
  return (
    <div className="flex flex-col gap-2">
      <TextArea
        label={m.rules_privacy()}
        description={m.rules_privacy_hint()}
        rows={PRIVACY_ROWS}
        value={privacyText}
        onChange={type}
        error={errors.privacyText}
      />
      <p className="text-sm text-muted-foreground">
        {m.common_character_count({ count: characterCount(privacyText.trim()), max: MAX_PRIVACY_TEXT })}
      </p>
    </div>
  );
}

export { BudgetRules, PrivacyRule, SessionRules };
