import type { ReactElement, RefObject } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { ActiveFilters } from "./ActiveFilters.tsx";
import { FilterFailed } from "./FilterFailed.tsx";
import type { PublicStyle } from "./loadStudio.ts";
import { useFilterSheet } from "./useFilterSheet.ts";
import type { GalleryUrl } from "./useGalleryUrl.ts";

interface GalleryFiltersProps {
  slug: string;
  url: GalleryUrl;
  applied: readonly PublicStyle[];
  /** There is something to filter by, or a filter to change: "Filtrar" shows. */
  offered: boolean;
  /** The loader could not get the page the URL asks for. */
  failed: boolean;
  failure: number | undefined;
  /** "Filtrar": where focus goes when a filter, and what was pressed to remove it, are gone. */
  button: RefObject<HTMLButtonElement | null>;
  onClear: () => void;
}

/** "Filtrar" with its sheet, and the applied filters. The URL holds them: choosing navigates. */
function GalleryFilters({
  slug,
  url,
  applied,
  offered,
  failed,
  failure,
  button,
  onClear,
}: GalleryFiltersProps): ReactElement | undefined {
  const { change, loading } = url;
  const sheet = useFilterSheet();
  const { Sheet, setOpen, press } = sheet;
  const remove = useCallback(
    (removed: string) => {
      button.current?.focus();
      change((tags) => tags.filter((id) => id !== removed));
    },
    [button, change],
  );
  const apply = useCallback(
    (tags: string[]) => {
      setOpen(false);
      change(() => tags);
    },
    [change, setOpen],
  );

  if (!offered && !failed) {
    return undefined;
  }
  return (
    <div className="flex flex-col gap-4">
      {offered && (
        <div className="flex flex-wrap items-center gap-2">
          <Button
            ref={button}
            aria-haspopup="dialog"
            aria-expanded={sheet.open}
            isPending={loading || sheet.loading}
            onPress={press}
          >
            {applied.length === 0
              ? m.studio_gallery_filter()
              : m.studio_gallery_filter_count({ count: String(applied.length) })}
          </Button>
          <ActiveFilters applied={applied} onRemove={remove} onClear={onClear} />
        </div>
      )}
      {failed && <FilterFailed failure={failure} pending={loading} focusAfter={button} />}
      {sheet.failed && <ErrorNote>{m.studio_gallery_tags_failed()}</ErrorNote>}
      {Sheet !== undefined && (
        <Sheet
          slug={slug}
          open={sheet.open}
          tags={url.tags}
          applied={applied}
          onOpenChange={setOpen}
          onApply={apply}
          returnFocus={button}
        />
      )}
    </div>
  );
}

export { GalleryFilters };
