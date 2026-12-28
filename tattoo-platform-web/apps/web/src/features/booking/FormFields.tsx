import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import type { BodySide, BodyView } from "@/lib/intakeTerms.ts";
import { SIDE_LABELS, VIEW_LABELS, ZONE_LABELS, ZONES } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";
import { ChipGroup } from "@/ui/ChipGroup.tsx";
import { Select } from "@/ui/Select.tsx";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { FormAnswers, FormErrors } from "./formAnswers.ts";

const VIEWS: readonly BodyView[] = ["front", "back", "left", "right"];
const SIDES: readonly BodySide[] = ["left", "right", "center"];
const ROWS = 4;

interface FormFieldsProps {
  answers: FormAnswers;
  errors: FormErrors;
  onChange: (patch: Partial<FormAnswers>) => void;
}

/** The `onChange` of the field `field`, the same from one render to the next. */
function useField(onChange: FormFieldsProps["onChange"], field: keyof FormAnswers): (value: string) => void {
  return useCallback(
    (value: string) => {
      onChange({ [field]: value });
    },
    [field, onChange],
  );
}

/** Where on the body: all three or none, so each can be taken back. */
function PlaceFields({ answers, errors, onChange }: FormFieldsProps): ReactElement {
  const { view, zone, side } = answers;
  const views = useMemo(() => VIEWS.map((value) => ({ value, label: VIEW_LABELS[value]() })), []);
  const sides = useMemo(() => SIDES.map((value) => ({ value, label: SIDE_LABELS[value]() })), []);
  const zones = useMemo(
    () => [
      { value: "", label: m.form_zone_choose() },
      ...ZONES.map((value) => ({ value, label: ZONE_LABELS[value]() })),
    ],
    [],
  );
  const changeZone = useField(onChange, "zone");
  const changeView = useField(onChange, "view");
  const changeSide = useField(onChange, "side");
  return (
    <>
      <Select
        label={m.form_zone_label()}
        name="zone"
        value={zone}
        onChange={changeZone}
        options={zones}
        error={errors.zone}
      />
      <ChipGroup
        label={m.form_view_label()}
        value={view}
        onChange={changeView}
        options={views}
        error={errors.view}
        isClearable
      />
      <ChipGroup
        label={m.form_side_label()}
        value={side}
        onChange={changeSide}
        options={sides}
        error={errors.side}
        isClearable
      />
    </>
  );
}

/** What they want: everything can be left blank. */
function FormFields({ answers, errors, onChange }: FormFieldsProps): ReactElement {
  const changeIdea = useField(onChange, "idea");
  const changeBudget = useField(onChange, "budget");
  const changeWidth = useField(onChange, "width");
  const changeDesign = useField(onChange, "design");
  return (
    <>
      <p className="text-base text-muted-foreground">{m.form_optional()}</p>
      <TextArea
        label={m.form_idea_label()}
        name="idea"
        rows={ROWS}
        value={answers.idea}
        onChange={changeIdea}
        error={errors.idea}
        description={m.book_note_hint()}
      />
      <PlaceFields answers={answers} errors={errors} onChange={onChange} />
      <TextField
        label={m.form_width_label()}
        name="width"
        inputMode="decimal"
        autoComplete="off"
        value={answers.width}
        onChange={changeWidth}
        error={errors.width}
      />
      <TextArea
        label={m.form_design_label()}
        name="design"
        rows={ROWS}
        value={answers.design}
        onChange={changeDesign}
        error={errors.design}
        description={m.book_note_hint()}
      />
      <TextField
        label={m.form_budget_label()}
        name="budget"
        inputMode="decimal"
        autoComplete="off"
        value={answers.budget}
        onChange={changeBudget}
        error={errors.budget}
      />
    </>
  );
}

export { FormFields };
