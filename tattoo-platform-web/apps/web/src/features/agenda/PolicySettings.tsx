import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";

import { PolicyForm } from "./PolicyForm.tsx";
import { policiesQuery } from "./policyQueries.ts";
import { SettingsSection } from "./SettingsSection.tsx";

/** What a client should know before a session, in the studio's own words: the app suggests none. The owner's alone. */
function PolicySettings({ studioSlug }: { studioSlug: string }): ReactElement {
  const { data, isPending, error } = useQuery(policiesQuery(studioSlug));
  return (
    <SettingsSection id="agenda-policies-title" title={m.policy_title()} lead={m.policy_lead()}>
      {data === undefined ? (
        <LoadState isPending={isPending} error={error} failed={m.policy_failed} />
      ) : (
        <PolicyForm studioSlug={studioSlug} policies={data} />
      )}
    </SettingsSection>
  );
}

export { PolicySettings };
