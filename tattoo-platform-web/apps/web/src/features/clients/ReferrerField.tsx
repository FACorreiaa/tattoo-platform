import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Combobox } from "@/ui/Combobox.tsx";

import type { ClientRef } from "./clientQueries.ts";
import { MAX_OPTIONS, useClientSearch } from "./useClientSearch.ts";

interface ReferrerFieldProps {
  studioSlug: string;
  value: ClientRef | undefined;
  onChange: (value: ClientRef | undefined) => void;
  /** The client being edited: nobody refers themselves. */
  excludeId?: string | undefined;
  error?: string | undefined;
}

interface OptionsQuery {
  studioSlug: string;
  text: string;
  value: ClientRef | undefined;
  excludeId: string | undefined;
}

/** The clients matching what is typed; the current choice stays findable. */
function useOptions({ studioSlug, text, value, excludeId }: OptionsQuery): ClientRef[] {
  const clients = useClientSearch(studioSlug, text, value?.name);
  return useMemo(() => {
    const found = clients
      .filter((client) => client.id !== excludeId)
      .slice(0, MAX_OPTIONS)
      .map(({ id, name }) => ({ id, name }));
    return value === undefined || found.some(({ id }) => id === value.id) ? found : [value, ...found];
  }, [clients, excludeId, value]);
}

/**
 * "Referred by": a combobox over the clients the caller can see, searched on the server as
 * the name is typed (`GET /clients?q=`, debounced). Clearing the text clears the referrer.
 */
function ReferrerField({ studioSlug, value, onChange, excludeId, error }: ReferrerFieldProps): ReactElement {
  const [text, setText] = useState(value?.name ?? "");
  const options = useOptions({ studioSlug, text, value, excludeId });
  const type = useCallback(
    (next: string) => {
      setText(next);
      if (next.trim() === "") {
        onChange(undefined);
      }
    },
    [onChange],
  );
  const select = useCallback(
    (chosen: ClientRef) => {
      onChange(chosen);
      setText(chosen.name);
    },
    [onChange],
  );
  return (
    <Combobox
      label={m.client_referrer_label()}
      description={m.client_referrer_description()}
      inputValue={text}
      onInputChange={type}
      options={options}
      onSelect={select}
      emptyText={m.client_referrer_none()}
      error={error}
    />
  );
}

export { ReferrerField };
