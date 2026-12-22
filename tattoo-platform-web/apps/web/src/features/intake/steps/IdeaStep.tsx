import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import type { Source, YesNo } from "@/features/intake/answers.ts";
import { SOURCES } from "@/features/intake/answers.ts";
import { declineFor } from "@/features/intake/decline.ts";
import { IdeaField } from "@/features/intake/IdeaField.tsx";
import { optionsOf, SOURCE_LABELS, YES_NO_LABELS } from "@/features/intake/labels.ts";
import { ReferenceUploader } from "@/features/intake/ReferenceUploader.tsx";
import type { StepProps } from "@/features/intake/stepProps.ts";
import { m } from "@/paraglide/messages.js";
import { ChipGroup } from "@/ui/ChipGroup.tsx";
import { TextField } from "@/ui/TextField.tsx";

const YES_NO = ["yes", "no"] as const;

/** What the visitor wants: how they came, whether it covers another tattoo, the idea and its images. */
function IdeaStep({ intake, answers, errors, onChange, uploads, isSending }: StepProps): ReactElement {
  const sources = useMemo(() => optionsOf(SOURCES, SOURCE_LABELS), []);
  const yesNo = useMemo(() => optionsOf(YES_NO, YES_NO_LABELS), []);
  const changeSource = useCallback(
    (source: "" | Source) => {
      onChange({ source });
    },
    [onChange],
  );
  const changeReferrer = useCallback(
    (referrerName: string) => {
      onChange({ referrerName });
    },
    [onChange],
  );
  const changeFirst = useCallback(
    (firstTattoo: YesNo) => {
      onChange({ firstTattoo });
    },
    [onChange],
  );
  const changeCoverUp = useCallback(
    (coverUp: YesNo) => {
      onChange({ coverUp });
    },
    [onChange],
  );
  const changeIdea = useCallback(
    (idea: string) => {
      onChange({ idea });
    },
    [onChange],
  );
  // Said as soon as it is chosen; "Continuar" then says no for good.
  const declined = declineFor(intake, { coverUp: answers.coverUp === "yes" }) !== undefined;
  return (
    <>
      <ChipGroup
        label={m.intake_source_label()}
        value={answers.source}
        onChange={changeSource}
        options={sources}
        error={errors.source}
      />
      {answers.source === "referral" && (
        <TextField
          label={m.intake_referrer_label()}
          name="referrer"
          autoComplete="off"
          value={answers.referrerName}
          onChange={changeReferrer}
          error={errors.referrerName}
        />
      )}
      <ChipGroup
        isClearable
        label={m.intake_first_label()}
        value={answers.firstTattoo}
        onChange={changeFirst}
        options={yesNo}
      />
      <ChipGroup
        label={m.intake_cover_label()}
        value={answers.coverUp}
        onChange={changeCoverUp}
        options={yesNo}
        error={errors.coverUp ?? (declined ? m.intake_declined_cover_up() : undefined)}
      />
      <IdeaField value={answers.idea} onChange={changeIdea} error={errors.idea} />
      <ReferenceUploader uploads={uploads} isDisabled={isSending} />
    </>
  );
}

export { IdeaStep };
