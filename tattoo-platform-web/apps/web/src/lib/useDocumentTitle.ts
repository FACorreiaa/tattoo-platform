import { useEffect } from "react";

/** Sets the tab title, which is also the first thing a screen reader announces on a new page. */
function useDocumentTitle(title: string): void {
  useEffect(() => {
    document.title = title;
  }, [title]);
}

export { useDocumentTitle };
