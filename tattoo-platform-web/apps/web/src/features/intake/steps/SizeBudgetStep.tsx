import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { chosenCents } from "@/features/intake/amounts.ts";
import { BUDGET_MORE, BUDGET_UNSURE } from "@/features/intake/answers.ts";
import type { StepProps } from "@/features/intake/stepProps.ts";
import { budgetSteps, formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { ChipGroup } from "@/ui/ChipGroup.tsx";
import { TextField } from "@/ui/TextField.tsx";

interface MinimumNoticeProps {
  minimumCents: number;
  /** The minimum the visitor confirmed, in cents: only this one counts. */
  seenCents: number;
  error: string | undefined;
  onSeen: (cents: number) => void;
}

/** The studio's minimum, and that the visitor has seen it. Another minimum is asked about again. */
function MinimumNotice({ minimumCents, seenCents, error, onSeen }: MinimumNoticeProps): ReactElement {
  const change = useCallback(
    (isSeen: boolean) => {
      onSeen(isSeen ? minimumCents : 0);
    },
    [minimumCents, onSeen],
  );
  const amount = formatCents(minimumCents);
  return (
    <div className="flex flex-col gap-2">
      <p className="text-base">{m.intake_minimum({ amount })}</p>
      <Checkbox
        label={m.intake_minimum_ack({ amount })}
        name="minimum"
        isSelected={seenCents === minimumCents}
        onChange={change}
        error={error}
      />
    </div>
  );
}

interface BudgetChipsProps extends Pick<StepProps, "answers" | "errors" | "onChange"> {
  /** What the chips offer, in cents, smallest first. */
  amounts: readonly number[];
}

/** `offered` with the amount the visitor chose in its place, which the studio may have stopped offering since. */
function withChosen(offered: readonly number[], budget: string): readonly number[] {
  const chosen = chosenCents(budget);
  if (chosen === undefined || offered.includes(chosen)) {
    return offered;
  }
  return [...offered, chosen].toSorted((one, other) => one - other);
}

/** How much the visitor would spend at most: one of `amounts`, another one they type, or not sure yet. */
function BudgetChips({ amounts, answers, errors, onChange }: BudgetChipsProps): ReactElement {
  const options = useMemo(
    () => [
      ...amounts.map((cents) => ({
        value: String(cents),
        label: m.intake_budget_up_to({ amount: formatCents(cents) }),
      })),
      { value: BUDGET_MORE, label: m.intake_budget_more() },
      { value: BUDGET_UNSURE, label: m.intake_budget_unsure() },
    ],
    [amounts],
  );
  const changeBudget = useCallback(
    (budget: string) => {
      onChange({ budget });
    },
    [onChange],
  );
  const changeEuros = useCallback(
    (budgetEuros: string) => {
      onChange({ budgetEuros });
    },
    [onChange],
  );
  return (
    <>
      <ChipGroup
        label={m.intake_budget_label()}
        value={answers.budget}
        onChange={changeBudget}
        options={options}
        error={errors.budget}
      />
      {answers.budget === BUDGET_MORE && (
        <TextField
          label={m.intake_euros_label()}
          name="budget"
          inputMode="numeric"
          autoComplete="off"
          value={answers.budgetEuros}
          onChange={changeEuros}
          error={errors.budgetEuros}
        />
      )}
    </>
  );
}

/** How big, and how much the visitor would spend at most. */
function SizeBudgetStep({ intake, answers, errors, onChange }: StepProps): ReactElement {
  const { minSessionCents, budgetOptionsCents } = intake;
  const amounts = useMemo(
    () => withChosen(budgetSteps(minSessionCents, budgetOptionsCents), answers.budget),
    [answers.budget, budgetOptionsCents, minSessionCents],
  );
  const changeWidth = useCallback(
    (widthCm: string) => {
      onChange({ widthCm });
    },
    [onChange],
  );
  const changeSeen = useCallback(
    (minimumSeen: number) => {
      onChange({ minimumSeen });
    },
    [onChange],
  );
  const changeHeight = useCallback(
    (heightCm: string) => {
      onChange({ heightCm });
    },
    [onChange],
  );
  return (
    <>
      <div className="flex flex-col gap-2">
        <div className="grid grid-cols-2 items-start gap-4">
          <TextField
            label={m.intake_width_label()}
            name="width"
            inputMode="decimal"
            autoComplete="off"
            value={answers.widthCm}
            onChange={changeWidth}
            error={errors.widthCm}
          />
          <TextField
            label={m.intake_height_label()}
            name="height"
            inputMode="decimal"
            autoComplete="off"
            value={answers.heightCm}
            onChange={changeHeight}
            error={errors.heightCm}
          />
        </div>
        <p className="text-sm text-muted-foreground">{m.intake_size_hint()}</p>
      </div>
      {minSessionCents > 0 && (
        <MinimumNotice
          minimumCents={minSessionCents}
          seenCents={answers.minimumSeen}
          error={errors.minimumSeen}
          onSeen={changeSeen}
        />
      )}
      <BudgetChips amounts={amounts} answers={answers} errors={errors} onChange={onChange} />
    </>
  );
}

export { SizeBudgetStep };
