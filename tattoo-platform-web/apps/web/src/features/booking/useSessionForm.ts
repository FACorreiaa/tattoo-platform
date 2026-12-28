import { useCallback, useState } from "react";

import { useHistoryEntry } from "@/lib/useHistoryEntry.ts";

import type { FormAnswers, FormErrors } from "./formAnswers.ts";
import { problemsOf } from "./formAnswers.ts";
import { keepDraft } from "./formDrafts.ts";
import type { Stage } from "./useFormStage.ts";
import { useFormStage } from "./useFormStage.ts";
import { useSendForm } from "./useSendForm.ts";

interface SessionFormProps {
  slug: string;
  token: string;
  /** The studio had a form when the page was read. */
  isSent: boolean;
}

interface SessionFormState {
  stage: Stage;
  isSent: boolean;
  isSending: boolean;
  errors: FormErrors;
  /** Why the last send did not go through, when that is about no single answer. */
  problem: string | undefined;
  /** Goes up when the focus has to move: to what is wrong, else to the title. */
  moves: number;
  open: () => void;
  change: (patch: Partial<FormAnswers>) => void;
  submit: () => void;
}

/** The form of a session's private link: folded, read when it is asked for, and sent as often as they like. */
function useSessionForm({ slug, token, isSent: wasSent }: SessionFormProps): SessionFormState {
  const link = { slug, token, entry: useHistoryEntry() };
  const { entry } = link;
  const { stage, setStage } = useFormStage(link);
  const [moves, setMoves] = useState(0);
  const move = useCallback(() => {
    setMoves((count) => count + 1);
  }, []);
  const { hasSent, isSending, trouble, forget, submit } = useSendForm({ link, stage, setStage, onSettled: move });
  const open = useCallback(() => {
    setStage({ kind: "loading" });
    move();
  }, [move, setStage]);
  const change = useCallback(
    (patch: Partial<FormAnswers>) => {
      if (stage.kind === "open" && !isSending) {
        const answers = { ...stage.answers, ...patch };
        keepDraft(entry, answers);
        setStage({ ...stage, answers });
        forget();
      }
    },
    [entry, forget, isSending, setStage, stage],
  );
  const missing = trouble.isChecked && stage.kind === "open" ? problemsOf(stage.answers, stage.form) : {};
  const errors = { ...missing, ...trouble.refused };
  return {
    stage,
    isSent: wasSent || hasSent,
    isSending,
    errors,
    problem: trouble.problem,
    moves,
    open,
    change,
    submit,
  };
}

export type { SessionFormProps, SessionFormState };
export { useSessionForm };
