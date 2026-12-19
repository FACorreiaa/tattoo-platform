import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { portfolioFailureMessage } from "@/features/portfolio/portfolioQueries.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { ProfileForm } from "./ProfileForm.tsx";
import { profileQuery } from "./profileQueries.ts";

/** The profile in its form once loaded; while it loads, "A carregar…"; if it cannot be, why. */
function ProfileLoader({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const profile = useQuery(profileQuery(studioSlug));
  useRecheckWhenLost(profile.error);
  if (profile.isError) {
    return isStudioSwitch(profile.error) ? undefined : (
      <ErrorNote>{portfolioFailureMessage(profile.error, m.profile_load_failed)}</ErrorNote>
    );
  }
  if (profile.isPending) {
    return <output className="text-base text-muted-foreground">{m.common_loading()}</output>;
  }
  return <ProfileForm studioSlug={studioSlug} profile={profile.data} />;
}

export { ProfileLoader };
