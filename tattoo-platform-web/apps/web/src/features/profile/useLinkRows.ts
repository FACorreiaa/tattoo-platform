import { useCallback, useMemo, useState } from "react";

import type { LinkRow } from "./linkKinds.ts";
import { rowOf } from "./linkKinds.ts";
import type { StudioLink } from "./profileQueries.ts";
import { MAX_LINKS } from "./profileQueries.ts";

interface LinkRows {
  rows: readonly LinkRow[];
  change: (key: number, change: Partial<LinkRow>) => void;
  remove: (key: number) => void;
  /** A new Instagram link at the end, up to 5. */
  add: () => void;
}

/** The links as the form edits them, starting from the saved ones. */
function useLinkRows(saved: readonly StudioLink[]): LinkRows {
  const [rows, setRows] = useState<readonly LinkRow[]>(() => saved.map((link) => rowOf(link.kind, link.value)));
  const change = useCallback((key: number, update: Partial<LinkRow>) => {
    setRows((current) => current.map((row) => (row.key === key ? { ...row, ...update } : row)));
  }, []);
  const remove = useCallback((key: number) => {
    setRows((current) => current.filter((row) => row.key !== key));
  }, []);
  const add = useCallback(() => {
    setRows((current) => (current.length >= MAX_LINKS ? current : [...current, rowOf("instagram", "")]));
  }, []);
  return useMemo(() => ({ rows, change, remove, add }), [add, change, remove, rows]);
}

export type { LinkRows };
export { useLinkRows };
