import type { ReactElement } from "react";
import { useCallback } from "react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";
import { m } from "@/paraglide/messages.js";

import type { PublicStyle } from "./loadStudio.ts";

/** The "all" chip's value: a style's own value is its uuid, so the two never meet. */
const ALL = "all";

interface StyleChipsProps {
  styles: readonly PublicStyle[];
  /** The chosen style's id; all of the work when left out. */
  value: string | undefined;
  onChange: (style: string | undefined) => void;
}

/** "Todos" and one chip per style, one chosen at a time. Choosing the chosen chip again changes nothing. */
function StyleChips({ styles, value, onChange }: StyleChipsProps): ReactElement {
  const change = useCallback(
    (next: string) => {
      if (next !== "") {
        onChange(next === ALL ? undefined : next);
      }
    },
    [onChange],
  );
  return (
    <ToggleGroup
      type="single"
      variant="outline"
      aria-label={m.studio_gallery_styles()}
      value={value ?? ALL}
      onValueChange={change}
    >
      <ToggleGroupItem value={ALL}>{m.studio_gallery_style_all()}</ToggleGroupItem>
      {styles.map((style) => (
        <ToggleGroupItem key={style.id} value={style.id}>
          {style.name}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

export { StyleChips };
