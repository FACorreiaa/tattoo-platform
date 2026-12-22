import { useCallback, useState } from "react";

import type { Visitor } from "@/features/visitor/useVisitor.ts";

import type { AnswersPatch, IntakeAnswers } from "./answers.ts";
import type { FieldErrors } from "./checks.ts";
import { problemsOf } from "./checks.ts";
import type { DeclineCode, PublicIntake } from "./decline.ts";
import { declineFor } from "./decline.ts";
import type { StepId } from "./steps.ts";
import type { IntakeWork } from "./useIntakeWork.ts";
import { useIntakeWork } from "./useIntakeWork.ts";
import type { Refusals } from "./useRefusals.ts";
import { useRefusals } from "./useRefusals.ts";
import type { ScreenNavigation } from "./useScreen.ts";
import { useScreen } from "./useScreen.ts";
import type { SendState } from "./useSend.ts";
import { useSend } from "./useSend.ts";

interface IntakeFormProps {
  slug: string;
  intake: PublicIntake;
  visitor: Visitor;
  refreshRules: () => Promise<PublicIntake | undefined>;
  /** The studio is not there any more. */
  onGone: () => void;
}

interface IntakeFormState
  extends Pick<ScreenNavigation, "edit" | "go" | "screen">, Pick<Refusals, "refusals">, Omit<SendState, "send"> {
  answers: IntakeAnswers;
  /** The client the visitor is, unless they said the personal link is not theirs. */
  client: Visitor | undefined;
  uploads: IntakeWork["uploads"];
  errors: FieldErrors;
  /** What stands in the way that is about no single answer. */
  note: string | undefined;
  declined: DeclineCode | undefined;
  change: (patch: AnswersPatch) => void;
  /** "Continuar", or "Enviar" on the summary. */
  submit: () => void;
  /** From the decline screen back to the answer. */
  changeAnswer: () => void;
}

const NO_REFUSAL: { errors: FieldErrors; note?: string | undefined } = { errors: {} };
/** The step that holds the answer a studio said no to. */
const STEP_OF_DECLINE: Readonly<Record<DeclineCode, StepId>> = {
  declined_style: "idea",
  declined_cover_up: "idea",
  declined_placement: "placement",
  declined_below_minimum: "size",
};

/** The hard no that an answer given on `step` meets, if any. The budget's is said on its field. */
function declineOn(step: StepId, { coverUp, zone }: IntakeAnswers, intake: PublicIntake): DeclineCode | undefined {
  if (step === "idea") {
    return declineFor(intake, { coverUp: coverUp === "yes" });
  }
  return step === "placement" && zone !== "" ? declineFor(intake, { zone }) : undefined;
}

/** Whether the answers of a step let the visitor past it. */
interface Judge {
  decline: (step: StepId) => DeclineCode | undefined;
  problems: (step: StepId) => FieldErrors;
}

function judgeOf(answers: IntakeAnswers, intake: PublicIntake, known: boolean): Judge {
  return {
    decline: (step) => declineOn(step, answers, intake),
    problems: (step) => problemsOf(step, answers, { minSessionCents: intake.minSessionCents, known }),
  };
}

function isDone({ decline, problems }: Judge, step: StepId): boolean {
  return decline(step) === undefined && Object.keys(problems(step)).length === 0;
}

/** The whole form: its draft, session and images, where the visitor is in it, and what its buttons do. */
function useIntakeForm({ slug, intake, visitor, refreshRules, onGone }: IntakeFormProps): IntakeFormState {
  const work = useIntakeWork(slug);
  const { draft, update } = work.store;
  const client = visitor.known && !draft.notKnown ? visitor : undefined;
  const judge = judgeOf(draft, intake, client !== undefined);
  const { screen, go, advance, edit } = useScreen((step) => isDone(judge, step));
  const refusals = useRefusals();
  const { refusal, refuse, answer } = refusals;
  const [declined, setDeclined] = useState<DeclineCode>();
  const { sent, isSending, send } = useSend({
    slug,
    intake,
    refreshRules,
    work,
    client,
    refusals,
    onRefused: (outcome) => {
      if (outcome.kind === "gone") {
        onGone();
      } else if (outcome.kind === "declined") {
        setDeclined(outcome.code);
      } else {
        refuse(outcome.refusal);
        go(outcome.refusal.screen);
      }
    },
  });
  const change = useCallback(
    (patch: AnswersPatch) => {
      update(patch);
      answer(patch);
    },
    [answer, update],
  );
  const submit = (): void => {
    if (screen === "summary") {
      send();
    } else if (judge.decline(screen) !== undefined) {
      setDeclined(judge.decline(screen));
    } else if (isDone(judge, screen)) {
      refusals.forget();
      advance();
    } else {
      refuse({ screen, errors: judge.problems(screen) });
    }
  };
  const changeAnswer = (): void => {
    if (declined !== undefined) {
      setDeclined(undefined);
      go(STEP_OF_DECLINE[declined]);
    }
  };
  const here = refusal?.screen === screen ? refusal : NO_REFUSAL;
  return {
    answers: draft,
    client,
    uploads: work.uploads,
    screen,
    go,
    edit,
    errors: here.errors,
    note: here.note,
    declined,
    sent,
    isSending,
    refusals: refusals.refusals,
    change,
    submit,
    changeAnswer,
  };
}

export type { IntakeFormProps, IntakeFormState };
export { useIntakeForm };
