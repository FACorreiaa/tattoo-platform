import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation } from "@tanstack/react-query";
import { useContext } from "react";

import { actionsButtonId, FocusAfter, valueIn } from "./focusAfter.ts";
import type { Style } from "./stylesQueries.ts";
import { updateStyle } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

/** Moves a value to another group, then closes and sends focus after it. */
function useMove(studioSlug: string, styleId: string, close: () => void): UseMutationResult<Style, Error, string> {
  const refresh = useRefreshStyles(studioSlug);
  const focusAfter = useContext(FocusAfter);
  return useMutation({
    mutationFn: (target: string) => updateStyle(styleId, { groupId: target }),
    onSuccess: async (_moved, target) => {
      focusAfter({
        elementId: actionsButtonId(styleId),
        isShown: (catalogue) => valueIn(catalogue, styleId)?.groupId === target,
      });
      await refresh();
      close();
    },
    // A refusal usually means this screen is behind: read the groups again.
    onError: refresh,
  });
}

export { useMove };
