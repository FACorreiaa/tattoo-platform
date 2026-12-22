import type { Visitor } from "@/features/visitor/useVisitor.ts";

import type { AnswersPatch, IntakeAnswers } from "./answers.ts";
import type { FieldErrors } from "./checks.ts";
import type { PublicIntake } from "./decline.ts";
import type { UseReferenceUploads } from "./useReferenceUploads.ts";

/** What every step gets; each takes what it asks about. */
interface StepProps {
  slug: string;
  intake: PublicIntake;
  answers: IntakeAnswers;
  errors: FieldErrors;
  onChange: (patch: AnswersPatch) => void;
  uploads: UseReferenceUploads;
  /** The request is on its way: nothing can be added to it. */
  isSending: boolean;
  /** The client the visitor is, by their personal link, unless they said it is not theirs. */
  client: Visitor | undefined;
}

export type { StepProps };
