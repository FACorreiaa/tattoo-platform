import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { PublicStyle } from "./loadStudio.ts";

/** A name can be 40 characters long: on a phone it wraps inside its chip. */
const WRAPS = "max-w-full shrink whitespace-normal wrap-anywhere py-2";

/** A 20 px, 1.5 px-stroke cross, in `currentColor` (DESIGN.md section 7). */
function Cross(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="m5.5 5.5 9 9M14.5 5.5l-9 9" />
    </svg>
  );
}

function Chip({ tag, onRemove }: { tag: PublicStyle; onRemove: (id: string) => void }): ReactElement {
  const remove = useCallback(() => {
    onRemove(tag.id);
  }, [onRemove, tag.id]);
  return (
    <li className="max-w-full">
      <Button className={WRAPS} aria-label={m.studio_gallery_remove_tag({ name: tag.name })} onPress={remove}>
        {tag.name}
        <Cross />
      </Button>
    </li>
  );
}

interface ActiveFiltersProps {
  applied: readonly PublicStyle[];
  onRemove: (id: string) => void;
  onClear: () => void;
}

/** One removable chip per tag the gallery is filtered by, then "Limpar". */
function ActiveFilters({ applied, onRemove, onClear }: ActiveFiltersProps): ReactElement | undefined {
  if (applied.length === 0) {
    return undefined;
  }
  return (
    <>
      <ul className="contents">
        {applied.map((tag) => (
          <Chip key={tag.id} tag={tag} onRemove={onRemove} />
        ))}
      </ul>
      <Button onPress={onClear}>{m.studio_gallery_clear()}</Button>
    </>
  );
}

export { ActiveFilters };
