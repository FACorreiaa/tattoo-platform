import type { IntakeAnswers } from "./answers.ts";
import { NO_ANSWERS } from "./answers.ts";

/** A complete intake at a studio whose minimum is `minimumCents`, for tests. */
function answered(minimumCents: number): IntakeAnswers {
  return {
    ...NO_ANSWERS,
    source: "instagram",
    firstTattoo: "no",
    coverUp: "no",
    idea: "Uma andorinha em voo.",
    view: "front",
    zone: "forearm",
    side: "left",
    widthCm: "12,5",
    heightCm: "6",
    minimumSeen: minimumCents,
    budget: String(minimumCents === 0 ? "10000" : minimumCents),
    name: "Ana Silva",
    phone: "+351 912 345 678",
  };
}

export { answered };
