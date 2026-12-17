import { Navigate } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { useCallback } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import { NoStudio } from "./NoStudio.tsx";
import { StudioChooser } from "./StudioChooser.tsx";
import type { Me, Studio } from "./useMe.ts";
import { useMe } from "./useMe.ts";

/** What the console needs once a session and an active studio exist. */
interface ActiveSession {
  me: Me;
  studio: Studio;
}

function SessionLoading(): ReactElement {
  return (
    <div aria-busy="true" className="min-h-dvh bg-background">
      <output className="sr-only">{m.common_loading()}</output>
    </div>
  );
}

function SessionFailed({ onRetry }: { onRetry: () => void }): ReactElement {
  return (
    <CenteredPage corner={LocaleSwitcher}>
      <div className="flex flex-col gap-4">
        <h1 className={PAGE_TITLE}>{m.session_failed_title()}</h1>
        <p className="text-base text-muted-foreground">{m.session_failed_body()}</p>
      </div>
      <div>
        <Button variant="primary" onPress={onRetry}>
          {m.common_retry()}
        </Button>
      </div>
    </CenteredPage>
  );
}

/**
 * The console's gate. Signed out goes to `/login`; no membership is the "no studio yet" page; several
 * memberships and none active is the chooser; otherwise `children` gets the session and its studio.
 * A failed `/me` (not a 401) offers a retry rather than signing anyone out.
 */
function RequireSession({ children }: { children: (session: ActiveSession) => ReactNode }): ReactNode {
  const session = useMe();
  const { refetch } = session;
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  if (session.isPending) {
    return <SessionLoading />;
  }
  if (session.isError) {
    return <SessionFailed onRetry={retry} />;
  }
  if (session.data.status === "signed-out") {
    return <Navigate to="/login" replace />;
  }
  const { me } = session.data;
  if (me.memberships.length === 0) {
    return <NoStudio email={me.email} />;
  }
  if (me.activeTenant === null) {
    return <StudioChooser me={me} />;
  }
  return children({ me, studio: me.activeTenant });
}

export type { ActiveSession };
export { RequireSession };
