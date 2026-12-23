import type { ReactElement } from "react";
import { useMemo } from "react";

import { BackToStudio } from "@/features/studio/BackToStudio.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

interface DeclineScreenProps {
  slug: string;
  studioName: string;
  /** Why, in plain words. */
  reason: string;
  onChangeAnswer: () => void;
}

/** The studio does not take this work: said plainly, with the way to change the answer and the way back. */
function DeclineScreen({ slug, studioName, reason, onChangeAnswer }: DeclineScreenProps): ReactElement {
  const studio = useMemo(() => ({ slug, name: studioName }), [slug, studioName]);
  return (
    <>
      <div className="flex flex-col gap-4">
        <h1 tabIndex={-1} className={PAGE_TITLE}>
          {m.intake_declined_title({ studio: studioName })}
        </h1>
        <p className="text-base">{reason}</p>
        <p className="text-base text-muted-foreground">{m.intake_declined_body()}</p>
      </div>
      <div className="flex flex-col items-start gap-4">
        <Button onPress={onChangeAnswer}>{m.intake_declined_change()}</Button>
        <BackToStudio studio={studio} />
      </div>
    </>
  );
}

export { DeclineScreen };
