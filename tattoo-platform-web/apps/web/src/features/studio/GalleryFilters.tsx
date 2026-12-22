import { useNavigate } from "@tanstack/react-router";
import type { ReactElement, RefObject } from "react";
import { lazy, Suspense, useCallback, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { ActiveFilters } from "./ActiveFilters.tsx";
import type { GallerySearch } from "./gallerySearch.ts";
import type { PublicStyle } from "./loadStudio.ts";

// Its own chunk, fetched when "Filtrar" is first pressed: most visitors only look.
const FilterSheet = lazy(async () => {
  const module = await import("./FilterSheet.tsx");
  return { default: module.FilterSheet };
});

interface GalleryFiltersProps {
  slug: string;
  sort: GallerySearch["sort"];
  applied: readonly PublicStyle[];
  /** The loader could not get the page the URL asks for. */
  failed: boolean;
  /** "Filtrar": where focus goes when a filter, and what was pressed to remove it, are gone. */
  button: RefObject<HTMLButtonElement | null>;
  onClear: () => void;
}

/** "Filtrar" with its sheet, and the applied filters. The URL holds them: choosing navigates. */
function GalleryFilters({ slug, sort, applied, failed, button, onClear }: GalleryFiltersProps): ReactElement {
  const navigate = useNavigate();
  const show = useCallback(
    (tag: string[]) => {
      const search = { tag: tag.length > 0 ? tag : undefined, sort };
      void navigate({ to: "/$slug", params: { slug }, search, resetScroll: false });
    },
    [navigate, slug, sort],
  );
  const remove = useCallback(
    (removed: string) => {
      button.current?.focus();
      show(applied.map(({ id }) => id).filter((id) => id !== removed));
    },
    [applied, button, show],
  );

  const [sheetAsked, setSheetAsked] = useState(false);
  const [sheetOpen, setSheetOpen] = useState(false);
  const openSheet = useCallback(() => {
    setSheetAsked(true);
    setSheetOpen(true);
  }, []);
  const apply = useCallback(
    (tag: string[]) => {
      setSheetOpen(false);
      show(tag);
    },
    [show],
  );

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button ref={button} aria-haspopup="dialog" aria-expanded={sheetOpen} onPress={openSheet}>
          {applied.length === 0
            ? m.studio_gallery_filter()
            : m.studio_gallery_filter_count({ count: String(applied.length) })}
        </Button>
        <ActiveFilters applied={applied} onRemove={remove} onClear={onClear} />
      </div>
      {failed && <ErrorNote>{m.studio_gallery_filter_failed()}</ErrorNote>}
      {sheetAsked && (
        <Suspense>
          <FilterSheet
            slug={slug}
            open={sheetOpen}
            applied={applied}
            onOpenChange={setSheetOpen}
            onApply={apply}
            returnFocus={button}
          />
        </Suspense>
      )}
    </div>
  );
}

export { GalleryFilters };
