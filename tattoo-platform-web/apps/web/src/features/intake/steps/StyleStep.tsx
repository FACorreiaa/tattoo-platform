import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useRef } from "react";

import type { StepProps } from "@/features/intake/stepProps.ts";
import { StylePreview } from "@/features/intake/StylePreview.tsx";
import { m } from "@/paraglide/messages.js";
import { ChipGroup } from "@/ui/ChipGroup.tsx";

/** The studio's styles, and its work in the one picked. What the visitor makes of it is in `StyleActions`. */
function StyleStep({ slug, intake, answers, errors, onChange }: StepProps): ReactElement {
  const { styles } = intake;
  const { stylePick } = answers;
  const options = useMemo(
    () =>
      styles.map(({ id, name, groupName }) => ({
        value: id,
        label: name,
        group: groupName ?? m.studio_gallery_other_group(),
      })),
    [styles],
  );
  const pick = useCallback(
    (value: string) => {
      onChange({ stylePick: value });
    },
    [onChange],
  );
  const chips = useRef<HTMLDivElement>(null);
  const before = useRef(stylePick);
  // "Escolher outro" goes away with the choice: the focus goes to the styles.
  useEffect(() => {
    if (before.current !== "" && stylePick === "") {
      chips.current?.querySelector<HTMLElement>("[role=radio]")?.focus();
    }
    before.current = stylePick;
  }, [stylePick]);
  const style = styles.find(({ id }) => id === stylePick);
  return (
    <>
      <div ref={chips}>
        <ChipGroup
          label={m.intake_style_label()}
          value={stylePick}
          onChange={pick}
          options={options}
          error={errors.stylePick}
        />
      </div>
      {style !== undefined && <StylePreview slug={slug} style={style} />}
    </>
  );
}

export { StyleStep };
