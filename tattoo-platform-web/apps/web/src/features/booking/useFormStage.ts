import type { Dispatch, SetStateAction } from "react";
import { useEffect, useState } from "react";

import type { FormAnswers } from "./formAnswers.ts";
import { answersOf } from "./formAnswers.ts";
import type { PublicForm } from "./formApi.ts";
import { getForm } from "./formApi.ts";
import { draftOf } from "./formDrafts.ts";

type Stage =
  | { kind: "folded" }
  | { kind: "loading" }
  | { kind: "missing" }
  /** The session takes no form any more. */
  | { kind: "closed" }
  | { kind: "open"; form: PublicForm; answers: FormAnswers };

/** A session's private link, and its page's entry in the browser's history, which names what was typed. */
interface FormLink {
  slug: string;
  token: string;
  entry: string;
}

/** The form as the API gave it, with what was typed since. */
function stageOf(entry: string, form: PublicForm | undefined): Stage {
  if (form === undefined) {
    return { kind: "missing" };
  }
  return form.state === "closed"
    ? { kind: "closed" }
    : { kind: "open", form, answers: draftOf(entry) ?? answersOf(form) };
}

/** Where the form is: folded at first, unless something was typed before the page changed language. "loading" reads it. */
function useFormStage({ slug, token, entry }: FormLink): {
  stage: Stage;
  setStage: Dispatch<SetStateAction<Stage>>;
} {
  const [stage, setStage] = useState<Stage>(() => ({ kind: draftOf(entry) === undefined ? "folded" : "loading" }));
  const isLoading = stage.kind === "loading";
  useEffect(() => {
    let live = isLoading;
    void (async () => {
      const form = live ? await getForm(slug, token) : undefined;
      if (live) {
        setStage(stageOf(entry, form));
      }
    })();
    return () => {
      live = false;
    };
  }, [entry, isLoading, slug, token]);
  return { stage, setStage };
}

export type { FormLink, Stage };
export { stageOf, useFormStage };
