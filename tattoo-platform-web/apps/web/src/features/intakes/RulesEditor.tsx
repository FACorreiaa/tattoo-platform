import type { ReactElement } from "react";
import { useEffect, useRef } from "react";

import type { StyleGroupList } from "@/features/styles/groupsQueries.ts";

import { ExcludedStyles, ExcludedZones } from "./RulesChoices.tsx";
import { BudgetRules, PrivacyRule, SessionRules } from "./RulesFields.tsx";
import { RulesSaveBar } from "./RulesFrame.tsx";
import type { IntakeRules } from "./rulesQueries.ts";
import { useRulesForm } from "./useRulesForm.ts";

/** After a refused save, goes to the first invalid control, or to the first of the group at fault. */
function focusFault(form: HTMLElement): void {
  const group = form.querySelector("fieldset > [role=alert]")?.parentElement;
  const fault = form.querySelector<HTMLElement>("[aria-invalid=true]") ?? group?.querySelector("input, button");
  fault?.focus();
}

interface RulesEditorProps {
  studioSlug: string;
  rules: IntakeRules;
  catalogue: StyleGroupList;
}

/** The studio's intake rules as a form that starts from `rules`: rendered only once they are here. */
function RulesEditor({ studioSlug, rules, catalogue }: RulesEditorProps): ReactElement {
  const form = useRulesForm(studioSlug, rules, catalogue);
  const { draft, errors, change } = form;
  const fields = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (Object.keys(errors).length > 0 && fields.current !== null) {
      focusFault(fields.current);
    }
  }, [errors]);
  return (
    <div ref={fields} className="flex flex-col gap-8">
      <ExcludedStyles draft={draft} error={errors.styles} onChange={change} catalogue={catalogue} />
      <ExcludedZones draft={draft} error={errors.zones} onChange={change} />
      <SessionRules draft={draft} errors={errors} onChange={change} />
      <BudgetRules draft={draft} errors={errors} onChange={change} />
      <PrivacyRule draft={draft} errors={errors} onChange={change} />
      <RulesSaveBar form={form} />
    </div>
  );
}

export { RulesEditor };
