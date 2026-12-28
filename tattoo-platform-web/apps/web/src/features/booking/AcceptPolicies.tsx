import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";

import type { FormAnswers } from "./formAnswers.ts";
import type { PublicForm } from "./formApi.ts";
import { hasPolicies } from "./policyText.ts";
import { PolicyTexts } from "./PolicyTexts.tsx";

interface AcceptPoliciesProps {
  form: PublicForm;
  accepted: number | undefined;
  error: string | undefined;
  onChange: (patch: Partial<FormAnswers>) => void;
}

/** The studio's policies in full, the care before and after too, and that they accept them as they are now. */
function AcceptPolicies({ form, accepted, error, onChange }: AcceptPoliciesProps): ReactElement | undefined {
  const { policies, policyVersion } = form;
  const change = useCallback(
    (isAccepted: boolean) => {
      onChange({ accepted: isAccepted ? policyVersion : undefined });
    },
    [onChange, policyVersion],
  );
  if (!hasPolicies(policies, true)) {
    return undefined;
  }
  return (
    <>
      <PolicyTexts policies={policies} hasAftercare />
      <div className="flex flex-col gap-2">
        <Checkbox
          label={m.form_policies_accept()}
          name="policies"
          isSelected={accepted === policyVersion}
          onChange={change}
          error={error}
        />
      </div>
    </>
  );
}

export { AcceptPolicies };
