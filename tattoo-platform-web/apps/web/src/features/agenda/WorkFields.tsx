import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { typedEuros } from "@/lib/typedEuros.ts";
import { m } from "@/paraglide/messages.js";
import { Select } from "@/ui/Select.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { BookDraft, BookErrors } from "./bookSession.ts";
import { priceOf } from "./serviceForm.ts";
import type { Service } from "./serviceQueries.ts";
import type { ChangeField } from "./useDraftForm.ts";
import { useSetField } from "./useDraftForm.ts";

interface WorkFieldsProps {
  /** The ones that can still be chosen. */
  services: readonly Service[];
  draft: BookDraft;
  change: ChangeField<BookDraft>;
  patch: (fields: Partial<BookDraft>) => void;
  errors: BookErrors;
}

/** What the price means as it is now: a service's starting price is not an agreed one. */
function priceHint({ price, servicePrice }: BookDraft, service: Service | undefined): string | undefined {
  if (service === undefined) {
    return m.session_price_hint();
  }
  return service.priceFrom && priceOf(price) === servicePrice ? m.session_price_from_hint() : undefined;
}

/** What the session is: a service, which fills its length and its price, or other work by its name. */
function WorkFields({ services, draft, change, patch, errors }: WorkFieldsProps): ReactElement {
  const setServiceName = useSetField(change, "serviceName");
  const setPrice = useSetField(change, "price");
  const service = services.find(({ id }) => id === draft.service);
  const options = useMemo(
    () => [
      { value: "", label: m.session_service_other() },
      ...services.map(({ id, name }) => ({ value: id, label: name })),
    ],
    [services],
  );
  const choose = useCallback(
    (id: string) => {
      const chosen = services.find((each) => each.id === id);
      if (chosen === undefined) {
        patch({ service: "", price: "", servicePrice: undefined });
        return;
      }
      const { durationMinutes, priceCents } = chosen;
      const price = typedEuros(priceCents);
      patch({ service: id, price, servicePrice: priceCents, duration: String(durationMinutes) });
    },
    [patch, services],
  );
  return (
    <>
      <Select
        label={m.session_service_label()}
        value={draft.service}
        onChange={choose}
        options={options}
        error={errors.service}
      />
      {draft.service === "" ? (
        <TextField
          label={m.session_service_name_label()}
          autoComplete="off"
          value={draft.serviceName}
          onChange={setServiceName}
          error={errors.serviceName}
        />
      ) : undefined}
      <TextField
        label={m.services_price_label()}
        description={priceHint(draft, service)}
        inputMode="decimal"
        autoComplete="off"
        value={draft.price}
        onChange={setPrice}
        error={errors.price}
      />
    </>
  );
}

export { WorkFields };
