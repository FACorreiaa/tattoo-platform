import type { ReactElement } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";
import { m } from "@/paraglide/messages.js";
import { CenteredPage } from "@/ui/CenteredPage.tsx";

/** `/{slug}/poll/{pollId}`: a studio's poll, opened from an Instagram story. */
function PollPage(_props: { slug: string; pollId: string }): ReactElement {
  return (
    <CenteredPage corner={Preferences}>
      <output className="text-lg text-muted-foreground">{m.common_loading()}</output>
    </CenteredPage>
  );
}

export { PollPage };
