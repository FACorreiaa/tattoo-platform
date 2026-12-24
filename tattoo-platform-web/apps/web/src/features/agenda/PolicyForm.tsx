import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { Policies } from "./policyQueries.ts";
import { SaveBar } from "./SaveBar.tsx";
import { useSetField } from "./useDraftForm.ts";
import { usePolicyForm } from "./usePolicyForm.ts";

const ROWS = 4;

/** The policies, each in its own field, all of which may be blank. */
function PolicyForm({ studioSlug, policies }: { studioSlug: string; policies: Policies }): ReactElement {
  const form = usePolicyForm(studioSlug, policies);
  const { draft, change, errors, submit, fieldsRef } = form;
  const setDeposit = useSetField(change, "deposit");
  const setCancellation = useSetField(change, "cancellation");
  const setMinAge = useSetField(change, "minAge");
  const setPreCare = useSetField(change, "preCare");
  const setAftercare = useSetField(change, "aftercare");
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <div ref={fieldsRef} className="flex flex-col gap-6">
        <TextArea
          label={m.policy_deposit()}
          rows={ROWS}
          value={draft.deposit}
          onChange={setDeposit}
          error={errors.deposit}
        />
        <TextArea
          label={m.policy_cancellation()}
          rows={ROWS}
          value={draft.cancellation}
          onChange={setCancellation}
          error={errors.cancellation}
        />
        <TextField
          label={m.policy_min_age()}
          description={m.policy_min_age_hint()}
          inputMode="numeric"
          autoComplete="off"
          value={draft.minAge}
          onChange={setMinAge}
          error={errors.minAge}
        />
        <TextArea
          label={m.policy_pre_care()}
          rows={ROWS}
          value={draft.preCare}
          onChange={setPreCare}
          error={errors.preCare}
        />
        <TextArea
          label={m.policy_aftercare()}
          rows={ROWS}
          value={draft.aftercare}
          onChange={setAftercare}
          error={errors.aftercare}
        />
      </div>
      <SaveBar form={form} label={m.policy_save()} saved={m.policy_saved()} />
    </form>
  );
}

export { PolicyForm };
