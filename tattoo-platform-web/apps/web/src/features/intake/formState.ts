import type { Visitor } from "@/features/visitor/getVisitor.ts";

import type { AnswersPatch, IntakeAnswers } from "./answers.ts";
import type { FieldErrors } from "./checks.ts";
import type { DeclineCode, PublicIntake } from "./decline.ts";
import type { SentIntake } from "./sentIntakes.ts";
import type { IntakeWork } from "./useIntakeWork.ts";
import type { Refusals } from "./useRefusals.ts";
import type { ScreenNavigation } from "./useScreen.ts";
import type { SendState } from "./useSend.ts";
import type { StyleChoice } from "./useStyleChoice.ts";

interface IntakeFormProps {
  slug: string;
  intake: PublicIntake;
  visitor: Visitor;
  refreshRules: () => Promise<PublicIntake | undefined>;
  /** The studio is not there any more. */
  onGone: () => void;
}

interface IntakeFormState
  extends Omit<ScreenNavigation, "advance">, Pick<Refusals, "refusals">, Omit<SendState, "send"> {
  answers: IntakeAnswers;
  /** The client the visitor is, unless they said the personal link is not theirs. */
  client: Visitor | undefined;
  /** The guest artist it is for; none for the studio. */
  guest: PublicIntake["guests"][number] | undefined;
  uploads: IntakeWork["uploads"];
  errors: FieldErrors;
  /** What stands in the way that is about no single answer. */
  note: string | undefined;
  declined: DeclineCode | undefined;
  /** What was sent, once it was. */
  sent: SentIntake | undefined;
  /** The style step's own buttons. */
  styleChoice: StyleChoice;
  change: (patch: AnswersPatch) => void;
  /** "Continuar", or "Enviar" on the summary. */
  submit: () => void;
  /** From the decline screen back to the answer. */
  changeAnswer: () => void;
}

export type { IntakeFormProps, IntakeFormState };
