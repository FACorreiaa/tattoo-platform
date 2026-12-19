import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { Select } from "@/ui/Select.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { LinkRow } from "./linkKinds.ts";
import { KIND_HINTS, KIND_LABELS } from "./linkKinds.ts";
import { LINK_KINDS } from "./profileQueries.ts";

interface LinkFieldsProps {
  row: LinkRow;
  index: number;
  error: string | undefined;
  onChange: (key: number, change: Partial<LinkRow>) => void;
  onRemove: (key: number) => void;
}

/** One link: its kind (a native select), its value with a hint for that kind, and a button to remove it. */
function LinkFields({ row, index, error, onChange, onRemove }: LinkFieldsProps): ReactElement {
  const number = index + 1;
  const options = useMemo(() => LINK_KINDS.map((kind) => ({ value: kind, label: KIND_LABELS[kind]() })), []);
  const changeKind = useCallback(
    (value: string) => {
      const chosen = LINK_KINDS.find((kind) => kind === value);
      if (chosen !== undefined) {
        onChange(row.key, { kind: chosen });
      }
    },
    [onChange, row.key],
  );
  const changeValue = useCallback(
    (value: string) => {
      onChange(row.key, { value });
    },
    [onChange, row.key],
  );
  const remove = useCallback(() => {
    onRemove(row.key);
  }, [onRemove, row.key]);
  return (
    <li className="flex flex-col gap-3 py-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
        <Select
          label={m.profile_link_kind_label({ number })}
          value={row.kind}
          onChange={changeKind}
          options={options}
          className="sm:w-48"
        />
        <TextField
          label={m.profile_link_value_label({ number })}
          description={KIND_HINTS[row.kind]()}
          value={row.value}
          onChange={changeValue}
          error={error}
          type={row.kind === "email" ? "email" : "text"}
          inputMode={row.kind === "website" ? "url" : undefined}
          autoComplete="off"
          className="flex-1"
        />
      </div>
      <div>
        <Button aria-label={m.profile_link_remove_named({ number })} onPress={remove}>
          {m.media_remove()}
        </Button>
      </div>
    </li>
  );
}

export { LinkFields };
