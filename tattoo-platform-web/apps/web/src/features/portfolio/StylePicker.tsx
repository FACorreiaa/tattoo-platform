import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { MAX_POST_STYLES } from "./portfolioQueries.ts";
import type { PostStyles } from "./usePostStyles.ts";

interface StylePickerProps {
  styles: PostStyles;
  error?: string | undefined;
}

/**
 * The post's style tags: up to three of the studio's active styles, as 44 px toggles. With three chosen the
 * rest are disabled and a line says why; unpicking one frees them.
 */
function StylePicker({ styles: state, error }: StylePickerProps): ReactElement | undefined {
  const { listed, failed, choose } = state;
  // Ids of styles no longer listed stay out of the group's value: the save drops them (`styleIdsToSend`).
  const chosen = useMemo(
    () => state.chosen.filter((id) => listed?.some((style) => style.id === id) === true),
    [listed, state.chosen],
  );
  const full = chosen.length >= MAX_POST_STYLES;
  const change = useCallback(
    (next: string[]) => {
      choose(next.slice(0, MAX_POST_STYLES));
    },
    [choose],
  );
  if (failed) {
    return <ErrorNote>{m.post_styles_failed()}</ErrorNote>;
  }
  if (listed === undefined || listed.length === 0) {
    return undefined;
  }
  return (
    <div className="flex flex-col gap-2">
      <span id="post-styles-label" className="text-base font-medium">
        {m.post_styles_label()}
      </span>
      <ToggleGroup
        type="multiple"
        variant="outline"
        aria-labelledby="post-styles-label"
        value={chosen}
        onValueChange={change}
      >
        {listed.map((style) => (
          <ToggleGroupItem key={style.id} value={style.id} disabled={full && !chosen.includes(style.id)}>
            {style.name}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <p className="text-sm text-muted-foreground">{full ? m.post_styles_full() : m.post_styles_hint()}</p>
      {error !== undefined && <ErrorNote>{error}</ErrorNote>}
    </div>
  );
}

export type { StylePickerProps };
export { StylePicker };
