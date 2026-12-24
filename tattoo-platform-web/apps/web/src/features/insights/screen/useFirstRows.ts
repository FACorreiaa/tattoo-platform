import { useCallback, useState } from "react";

/** How many rows a list of the insights screen shows before "Ver mais". */
const FIRST_ROWS = 5;

interface FirstRows<Item> {
  /** The rows to show now. */
  shown: readonly Item[];
  /** Whether there are rows beyond the first ones, so the list needs its button. */
  hasMore: boolean;
  isOpen: boolean;
  toggle: () => void;
}

/** The first rows of a list, and all of them once opened. */
function useFirstRows<Item>(items: readonly Item[]): FirstRows<Item> {
  const [isOpen, setIsOpen] = useState(false);
  const toggle = useCallback(() => {
    setIsOpen((open) => !open);
  }, []);
  return {
    shown: isOpen ? items : items.slice(0, FIRST_ROWS),
    hasMore: items.length > FIRST_ROWS,
    isOpen,
    toggle,
  };
}

export type { FirstRows };
export { FIRST_ROWS, useFirstRows };
