import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { StudioPolicies } from "./policyText.ts";
import { hasPolicies } from "./policyText.ts";
import { PolicyTexts } from "./PolicyTexts.tsx";

/** "Políticas e segurança" in full, where they are to be read before going on. Nothing when the studio wrote none. */
function OpenPolicies({ policies }: { policies: StudioPolicies | undefined }): ReactElement | undefined {
  return hasPolicies(policies) ? (
    <div className="flex flex-col gap-4">
      <h2 className="text-xl font-semibold">{m.offer_policies()}</h2>
      <PolicyTexts policies={policies} />
    </div>
  ) : undefined;
}

export { OpenPolicies };
