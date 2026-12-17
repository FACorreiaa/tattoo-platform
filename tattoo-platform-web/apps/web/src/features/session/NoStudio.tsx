import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { m } from "@/paraglide/messages.js";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import { SignOutButton } from "./SignOutButton.tsx";

/** A user with no membership: a full-page empty state that explains, not an error (DESIGN.md section 8). */
function NoStudio({ email }: { email: string }): ReactElement {
  return (
    <CenteredPage corner={LocaleSwitcher}>
      <section data-testid="no-studio" aria-labelledby="no-studio-title" className="flex flex-col gap-8">
        <div className="flex flex-col gap-4">
          <h1 id="no-studio-title" className={PAGE_TITLE}>
            {m.no_studio_title()}
          </h1>
          <p className="text-base text-muted-foreground">{m.no_studio_body()}</p>
          <p className="text-sm break-words text-subtle-foreground">{m.session_signed_in_as({ email })}</p>
        </div>
        <div>
          <SignOutButton />
        </div>
      </section>
    </CenteredPage>
  );
}

export { NoStudio };
