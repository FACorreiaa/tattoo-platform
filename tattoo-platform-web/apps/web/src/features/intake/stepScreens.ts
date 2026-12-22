import type { ComponentType } from "react";

import type { StepProps } from "./stepProps.ts";
import type { StepId } from "./steps.ts";
import { ContactStep } from "./steps/ContactStep.tsx";
import { IdeaStep } from "./steps/IdeaStep.tsx";
import { PlacementStep } from "./steps/PlacementStep.tsx";
import { SizeBudgetStep } from "./steps/SizeBudgetStep.tsx";
import { StyleStep } from "./steps/StyleStep.tsx";

/** What each step asks. */
const STEP_SCREENS: Readonly<Record<StepId, ComponentType<StepProps>>> = {
  style: StyleStep,
  idea: IdeaStep,
  placement: PlacementStep,
  size: SizeBudgetStep,
  contact: ContactStep,
};

export { STEP_SCREENS };
