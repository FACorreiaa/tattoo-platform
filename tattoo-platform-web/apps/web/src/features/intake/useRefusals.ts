import { useCallback, useState } from "react";

import type { AnswersPatch } from "./answers.ts";
import type { ScreenId } from "./steps.ts";
import type { Refusal } from "./submission.ts";

interface Refusals {
  /** What stands in the visitor's way, and on which screen. */
  refusal: Refusal | undefined;
  /** Counts the times something was refused, so that each one moves focus to it. */
  refusals: number;
  refuse: (refusal: Refusal) => void;
  forget: () => void;
  /** Lets go of what `patch` just answered. */
  answer: (patch: AnswersPatch) => void;
}

/** `refusal` without what `patch` just answered. WhatsApp and Instagram stand in for each other. */
function without(refusal: Refusal | undefined, patch: AnswersPatch): Refusal | undefined {
  if (refusal === undefined) {
    return undefined;
  }
  const isReach = "phone" in patch || "instagram" in patch;
  const errors = Object.entries(refusal.errors).filter(
    ([field]) => !(field in patch) && !(isReach && (field === "phone" || field === "instagram")),
  );
  return { screen: refusal.screen, errors: Object.fromEntries(errors) };
}

/** What stands in the way on `screen`: the errors on its fields, and what is about no single answer. */
function refusedOn(screen: ScreenId, { refusal }: Refusals): Pick<Refusal, "errors"> & { note: string | undefined } {
  return refusal?.screen === screen ? { errors: refusal.errors, note: refusal.note } : { errors: {}, note: undefined };
}

/** What was refused last, by the form or by the API. */
function useRefusals(): Refusals {
  const [refusal, setRefusal] = useState<Refusal>();
  const [refusals, setRefusals] = useState(0);
  const refuse = useCallback((next: Refusal) => {
    setRefusal(next);
    setRefusals((count) => count + 1);
  }, []);
  const forget = useCallback(() => {
    setRefusal(undefined);
  }, []);
  const answer = useCallback((patch: AnswersPatch) => {
    setRefusal((current) => without(current, patch));
  }, []);
  return { refusal, refusals, refuse, forget, answer };
}

export type { Refusals };
export { refusedOn, useRefusals };
