import type { ParsedLocation } from "@tanstack/react-router";
import { useLocation, useRouter } from "@tanstack/react-router";
import { useState } from "react";

/** Whether `pathname` is the form's own at the studio `slug`. */
function isFormPath(pathname: string, slug: string): boolean {
  return pathname.replace(/\/$/u, "") === `/${slug}/intake`;
}

/**
 * The form's own location. On the way to another page the router gives that page's while its data loads, with
 * the form still on the screen: then this is the last one the form had.
 */
function useFormLocation(slug: string): ParsedLocation {
  const { state } = useRouter();
  const location = useLocation();
  const isOwn = isFormPath(location.pathname, slug);
  // Remounted on the way out, by a change of language: the entry it is still on is the one last arrived at.
  const [last, setLast] = useState(() => (isOwn ? location : (state.resolvedLocation ?? location)));
  if (isOwn && last !== location) {
    setLast(location);
  }
  return isOwn ? location : last;
}

export { isFormPath, useFormLocation };
