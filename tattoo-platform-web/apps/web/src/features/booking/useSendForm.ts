import { useCallback, useState } from "react";

import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { FormErrors } from "./formAnswers.ts";
import { fieldRefusal, inputOf, noteRefusal, problemsOf } from "./formAnswers.ts";
import type { FormAnswer } from "./formApi.ts";
import { getForm, sendForm } from "./formApi.ts";
import { dropDraft } from "./formDrafts.ts";
import type { FormLink, Stage } from "./useFormStage.ts";
import { stageOf } from "./useFormStage.ts";

/** Why nothing was sent, or why what was sent did not go through. */
interface Trouble {
  /** A send was stopped for what is wrong: from then on each answer says so as it stands. */
  isChecked: boolean;
  refused?: FormErrors | undefined;
  problem?: string | undefined;
}

const NO_TROUBLE: Trouble = { isChecked: false };

function troubleOf(answer: FormAnswer): Trouble {
  if (answer.kind === "stored") {
    return NO_TROUBLE;
  }
  if (answer.kind === "unknown") {
    return { isChecked: false, problem: m.form_error_unknown() };
  }
  const refused = fieldRefusal(answer.code);
  return { isChecked: false, refused, problem: refused === undefined ? noteRefusal(answer.code) : undefined };
}

/** Where the form goes once a send was answered; undefined when it stays as it is. */
async function stageAfter(answer: FormAnswer, { slug, token, entry }: FormLink): Promise<Stage | undefined> {
  if (answer.kind === "stored") {
    dropDraft(entry);
    return { kind: "folded" };
  }
  if (answer.kind === "refused" && answer.code === "policy_outdated") {
    const form = await getForm(slug, token);
    return form === undefined ? undefined : stageOf(entry, form);
  }
  return undefined;
}

interface SendFormOptions {
  link: FormLink;
  stage: Stage;
  setStage: (stage: Stage) => void;
  /** A send was stopped, or answered. */
  onSettled: () => void;
}

interface SendFormState {
  /** It went through at least once since the page was opened. */
  hasSent: boolean;
  isSending: boolean;
  trouble: Trouble;
  /** An answer changed: what the last send said was about the ones before. */
  forget: () => void;
  submit: () => void;
}

/** Sends the form, once at a time, unless something in it is wrong. */
function useSendForm({ link, stage, setStage, onSettled }: SendFormOptions): SendFormState {
  const { slug, token, entry } = link;
  const flight = useSingleFlight();
  const [hasSent, setHasSent] = useState(false);
  const [isSending, setIsSending] = useState(false);
  const [trouble, setTrouble] = useState(NO_TROUBLE);
  const forget = useCallback(() => {
    setTrouble(({ isChecked }) => ({ isChecked }));
  }, []);
  const submit = useCallback(() => {
    if (stage.kind !== "open" || !flight.begin()) {
      return;
    }
    const { form, answers } = stage;
    if (Object.keys(problemsOf(answers, form)).length > 0) {
      flight.end();
      setTrouble({ isChecked: true });
      onSettled();
      return;
    }
    setIsSending(true);
    void (async () => {
      const answer = await sendForm(slug, token, inputOf(answers, form));
      const next = await stageAfter(answer, { slug, token, entry });
      flight.end();
      setIsSending(false);
      setHasSent((had) => had || answer.kind === "stored");
      setTrouble(troubleOf(answer));
      if (next !== undefined) {
        setStage(next);
      }
      onSettled();
    })();
  }, [entry, flight, onSettled, setStage, slug, stage, token]);
  return { hasSent, isSending, trouble, forget, submit };
}

export { useSendForm };
