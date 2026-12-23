import type { ReactElement, Ref } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { Select } from "@/ui/Select.tsx";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { ServiceDraft, ServiceErrors } from "./serviceForm.ts";
import { durationOptions } from "./serviceForm.ts";
import type { ChangeField } from "./useDraftForm.ts";
import { useSetField } from "./useDraftForm.ts";

const DESCRIPTION_ROWS = 3;

interface ServiceFieldsProps {
  draft: ServiceDraft;
  errors: ServiceErrors;
  onChange: ChangeField<ServiceDraft>;
  nameRef: Ref<HTMLInputElement>;
}

function ServiceFields({ draft, errors, onChange, nameRef }: ServiceFieldsProps): ReactElement {
  const setName = useSetField(onChange, "name");
  const setDescription = useSetField(onChange, "description");
  const setPrice = useSetField(onChange, "price");
  const setPriceFrom = useSetField(onChange, "priceFrom");
  const setDuration = useSetField(onChange, "duration");
  const setDeposit = useSetField(onChange, "deposit");
  const setBookableOnline = useSetField(onChange, "bookableOnline");
  const durations = useMemo(() => durationOptions(), []);
  return (
    <div className="flex flex-col gap-6">
      <TextField
        label={m.services_name_label()}
        autoComplete="off"
        isRequired
        inputRef={nameRef}
        value={draft.name}
        onChange={setName}
        error={errors.name}
      />
      <TextArea
        label={m.services_description_label()}
        description={m.services_description_hint()}
        rows={DESCRIPTION_ROWS}
        value={draft.description}
        onChange={setDescription}
        error={errors.description}
      />
      <div className="grid items-start gap-x-4 gap-y-6 sm:grid-cols-2">
        <div className="flex flex-col gap-2">
          <TextField
            label={m.services_price_label()}
            inputMode="decimal"
            autoComplete="off"
            isRequired
            value={draft.price}
            onChange={setPrice}
            error={errors.price}
          />
          <Checkbox label={m.services_price_from_label()} isSelected={draft.priceFrom} onChange={setPriceFrom} />
        </div>
        <TextField
          label={m.services_deposit_label()}
          description={m.services_deposit_hint()}
          inputMode="decimal"
          autoComplete="off"
          value={draft.deposit}
          onChange={setDeposit}
          error={errors.deposit}
        />
      </div>
      <div className="flex flex-col gap-2">
        <Select
          label={m.services_duration_label()}
          value={draft.duration}
          onChange={setDuration}
          options={durations}
          error={errors.duration}
        />
        <p className="text-sm text-muted-foreground">{m.services_duration_hint()}</p>
      </div>
      <div>
        <Checkbox label={m.services_online_label()} isSelected={draft.bookableOnline} onChange={setBookableOnline} />
        <p className="text-sm text-muted-foreground">{m.agenda_online_soon()}</p>
      </div>
    </div>
  );
}

export { ServiceFields };
