import type { ReactElement } from "react";

import type { Intake } from "@/features/intakes/intakeQueries.ts";

import type { ClientFieldsProps } from "./ClientFields.tsx";
import { ClientFields } from "./ClientFields.tsx";
import { LeadSummary } from "./LeadSummary.tsx";

interface WhoFieldsProps extends ClientFieldsProps {
  lead: Intake | undefined;
}

/** Who the session is for: the lead it was opened from, else whoever is chosen or typed. */
function WhoFields({ lead, studioSlug, draft, change, patch, errors, phoneCountry }: WhoFieldsProps): ReactElement {
  return lead === undefined ? (
    <ClientFields
      studioSlug={studioSlug}
      draft={draft}
      change={change}
      patch={patch}
      errors={errors}
      phoneCountry={phoneCountry}
    />
  ) : (
    <LeadSummary lead={lead} />
  );
}

export { WhoFields };
