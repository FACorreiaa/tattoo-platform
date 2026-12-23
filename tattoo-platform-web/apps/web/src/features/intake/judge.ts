import type { IntakeAnswers } from "./answers.ts";
import type { FieldErrors } from "./checks.ts";
import { problemsOf } from "./checks.ts";
import type { DeclineCode, PublicIntake } from "./decline.ts";
import { declineFor } from "./decline.ts";
import type { StepId } from "./steps.ts";

/** Whether the answers of a step let the visitor past it. */
interface Judge {
  decline: (step: StepId) => DeclineCode | undefined;
  problems: (step: StepId) => FieldErrors;
  isDone: (step: StepId) => boolean;
}

/** The hard no that an answer given on `step` meets, if any. The budget's is said on its field. */
function declineOn(step: StepId, answers: IntakeAnswers, intake: PublicIntake): DeclineCode | undefined {
  const { styleId, coverUp, zone } = answers;
  if (step === "style" && styleId !== "") {
    return declineFor(intake, { styleId });
  }
  if (step === "idea") {
    return declineFor(intake, { coverUp: coverUp === "yes" });
  }
  return step === "placement" && zone !== "" ? declineFor(intake, { zone }) : undefined;
}

/** `answers` against the studio's rules; a `known` client has no contact details to give. */
function judgeOf(answers: IntakeAnswers, intake: PublicIntake, known: boolean): Judge {
  const decline = (step: StepId): DeclineCode | undefined => declineOn(step, answers, intake);
  const { minSessionCents, phoneCountry } = intake;
  const problems = (step: StepId): FieldErrors => problemsOf(step, answers, { minSessionCents, phoneCountry, known });
  return {
    decline,
    problems,
    isDone: (step) => decline(step) === undefined && Object.keys(problems(step)).length === 0,
  };
}

export { judgeOf };
