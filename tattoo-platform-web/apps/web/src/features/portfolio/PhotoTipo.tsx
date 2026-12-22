import type { ReactElement } from "react";
import { useMemo } from "react";

import type { Style } from "@/features/styles/stylesQueries.ts";
import { m } from "@/paraglide/messages.js";
import { Select } from "@/ui/Select.tsx";

interface PhotoTipoProps {
  /** Which photo this is, for the field's label. */
  number: number;
  /** The Tipo's id; "" for none. */
  value: string;
  onChange: (styleId: string) => void;
  /** The photo group's active values. */
  values: readonly Style[];
  /** Set when `value` is archived: it stays on offer, labelled, to the photo that has it. */
  archivedName?: string | undefined;
}

/** What kind of photo this is: one of the photo group's values, or none. */
function PhotoTipo({ number, value, onChange, values, archivedName }: PhotoTipoProps): ReactElement {
  const options = useMemo(() => {
    const offered = [
      { value: "", label: m.post_image_type_none() },
      ...values.map(({ id, name }) => ({ value: id, label: name })),
    ];
    return archivedName === undefined
      ? offered
      : [...offered, { value, label: m.post_tags_archived({ name: archivedName }) }];
  }, [archivedName, value, values]);
  return <Select label={m.post_image_type_label({ number })} value={value} onChange={onChange} options={options} />;
}

export type { PhotoTipoProps };
export { PhotoTipo };
