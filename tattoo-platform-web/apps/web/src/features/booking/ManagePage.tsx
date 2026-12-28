import type { ReactElement } from "react";
import { useCallback, useEffect, useState } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";
import { m } from "@/paraglide/messages.js";
import { CenteredPage } from "@/ui/CenteredPage.tsx";

import type { LinkAnswer } from "./appointmentApi.ts";
import { cancelAppointment, getAppointment } from "./appointmentApi.ts";
import { LinkedSession } from "./LinkedSession.tsx";
import { StudioLink } from "./StudioLink.tsx";

/**
 * Keeps the page out of searches, and its address, which holds the token, out of the referrer other sites get. The
 * server sends the same as headers with the page; these are for a visitor who comes from another of our pages, and
 * for a proxy that sets a referrer policy of its own.
 */
function PrivatePage(): ReactElement {
  return (
    <>
      <meta name="referrer" content="same-origin" />
      <meta name="robots" content="noindex" />
    </>
  );
}

/**
 * `/{slug}/booking/{token}`: a session through its private link, for its client. Public, phone first, with no console
 * code and no view beacon. Opening it only reads, so a mail scanner that follows the link changes nothing. The route
 * keys it by the link.
 */
function ManagePage({ slug, token }: { slug: string; token: string }): ReactElement {
  const [answer, setAnswer] = useState<LinkAnswer>();
  const [isOver, setIsOver] = useState(false);
  useEffect(() => {
    let live = true;
    const load = async (): Promise<void> => {
      const next = await getAppointment(slug, token);
      if (live) {
        setAnswer(next);
      }
    };
    void load();
    return () => {
      live = false;
    };
  }, [slug, token]);
  // Pressed on the page, so it is still mounted when the answer comes back.
  const retry = useCallback(() => {
    setAnswer(undefined);
    void (async () => {
      setAnswer(await getAppointment(slug, token));
    })();
  }, [slug, token]);
  const cancel = useCallback(async () => {
    const result = await cancelAppointment(slug, token);
    if (result.kind === "open" || result.kind === "missing") {
      setAnswer(result);
    }
    if (result.kind === "over") {
      // It changed since the page was opened: how it stands now is the answer.
      const now = await getAppointment(slug, token);
      setIsOver(true);
      setAnswer(now);
    }
    return result;
  }, [slug, token]);
  return (
    <>
      <PrivatePage />
      <CenteredPage corner={Preferences}>
        {answer === undefined ? (
          <output className="text-lg text-muted-foreground">{m.common_loading()}</output>
        ) : (
          <>
            <LinkedSession
              slug={slug}
              token={token}
              answer={answer}
              isOver={isOver}
              onCancel={cancel}
              onRetry={retry}
            />
            <StudioLink slug={slug} />
          </>
        )}
      </CenteredPage>
    </>
  );
}

export { ManagePage };
