import { useCallback } from "react";

import type { PublicIntake } from "./decline.ts";
import type { IntakeFormState } from "./formState.ts";
import type { ScreenNavigation } from "./useScreen.ts";

/** What the visitor can do with the style they are looking at. */
interface StyleChoice {
  /** There is one to say yes to. */
  isPicked: boolean;
  /** "É isto que quero". */
  confirm: () => void;
  /** "Escolher outro". */
  another: () => void;
  /** "Ainda não sei": no style, and on. */
  unsure: () => void;
}

interface UseStyleChoice {
  styleChoice: StyleChoice;
  /** Opens a step from the summary: the style's on the one chosen, not on the last one looked at. */
  edit: ScreenNavigation["edit"];
}

/** The style step's answer, which its own buttons give: a chip only shows the studio's work in it. */
function useStyleChoice(
  { answers, change }: Pick<IntakeFormState, "answers" | "change">,
  styles: PublicIntake["styles"],
  { advance, edit }: Pick<ScreenNavigation, "advance" | "edit">,
): UseStyleChoice {
  const { styleId, stylePick } = answers;
  const isPicked = styles.some(({ id }) => id === stylePick);
  const choose = useCallback(
    (id: string) => {
      change({ styleId: id, stylePick: id });
      advance();
    },
    [advance, change],
  );
  const confirm = useCallback(() => {
    choose(stylePick);
  }, [choose, stylePick]);
  const unsure = useCallback(() => {
    choose("");
  }, [choose]);
  const another = useCallback(() => {
    change({ stylePick: "" });
  }, [change]);
  const editFrom = useCallback<ScreenNavigation["edit"]>(
    (step) => {
      if (step === "style") {
        change({ stylePick: styleId });
      }
      edit(step);
    },
    [change, edit, styleId],
  );
  return { styleChoice: { isPicked, confirm, another, unsure }, edit: editFrom };
}

export type { StyleChoice };
export { useStyleChoice };
