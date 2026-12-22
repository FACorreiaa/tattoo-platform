import type { ComponentType } from "react";
import { useCallback, useState } from "react";

import type { FilterSheetProps } from "./FilterSheet.tsx";
import { loadFilterSheet } from "./loadFilterSheet.ts";

interface FilterSheetState {
  /** The sheet, once its chunk is here. */
  Sheet: ComponentType<FilterSheetProps> | undefined;
  open: boolean;
  /** The chunk is on its way. */
  loading: boolean;
  /** The chunk did not arrive; pressing again asks for it again. */
  failed: boolean;
  press: () => void;
  setOpen: (open: boolean) => void;
}

/**
 * The filter sheet, fetched when "Filtrar" is first pressed: most visitors only look. Loaded by hand,
 * not with `React.lazy`, which keeps a failure for good and hands it to the page's error boundary.
 */
function useFilterSheet(): FilterSheetState {
  const [component, setComponent] = useState<ComponentType<FilterSheetProps>>();
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const press = useCallback(() => {
    if (component !== undefined) {
      setOpen(true);
      return;
    }
    setLoading(true);
    setFailed(false);
    void (async () => {
      try {
        const module = await loadFilterSheet();
        setComponent(() => module.FilterSheet);
        setOpen(true);
      } catch {
        setFailed(true);
      }
      setLoading(false);
    })();
  }, [component]);
  return { Sheet: component, open, loading, failed, press, setOpen };
}

export { useFilterSheet };
