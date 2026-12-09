import { Link, useNavigate } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { useCallback, useEffect, useState } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import { removeTokenFromAddress, tokenInAddress, verifyOnce } from "./verifyLink.ts";

type Shown = "pending" | "invalid" | "failed";

function Message({ title, body, children }: { title: string; body: string; children: ReactNode }): ReactElement {
  return (
    <>
      <div className="flex flex-col gap-4">
        <h1 className={PAGE_TITLE}>{title}</h1>
        <p className="text-base text-fg-muted">{body}</p>
      </div>
      {children}
    </>
  );
}

function NewLinkAction({ variant }: { variant: "primary" | "ghost" }): ReactElement {
  return (
    <Link to="/login" className={linkButtonStyles(variant, "self-start")}>
      {m.verify_new_link()}
    </Link>
  );
}

/**
 * One try at exchanging the token. Keyed by attempt in the page, so "try again" mounts a fresh one.
 * StrictMode runs the effect twice; both runs await the same request (`verifyOnce`), and only the
 * live run acts on the answer.
 */
function Verification({ token, onRetry }: { token: string | undefined; onRetry: () => void }): ReactElement {
  const navigate = useNavigate();
  const [shown, setShown] = useState<Shown>(token === undefined ? "invalid" : "pending");

  useEffect(() => {
    if (token === undefined) {
      return undefined;
    }
    removeTokenFromAddress();
    let live = true;
    async function settle(link: string): Promise<void> {
      const outcome = await verifyOnce(link);
      if (!live) {
        return;
      }
      if (outcome === "signed-in") {
        await navigate({ to: "/app", replace: true });
      } else {
        setShown(outcome);
      }
    }
    void settle(token);
    return () => {
      live = false;
    };
  }, [token, navigate]);

  if (shown === "pending") {
    return <output className="text-lg text-fg-muted">{m.verify_pending()}</output>;
  }
  if (shown === "invalid") {
    return (
      <Message title={m.verify_invalid_title()} body={m.verify_invalid_body()}>
        <NewLinkAction variant="primary" />
      </Message>
    );
  }
  return (
    <Message title={m.verify_failed_title()} body={m.verify_failed_body()}>
      <div className="flex flex-wrap gap-3">
        <Button variant="primary" onPress={onRetry}>
          {m.common_retry()}
        </Button>
        <NewLinkAction variant="ghost" />
      </div>
    </Message>
  );
}

/**
 * `/auth/verify?token=…`, the page the email links to. The token is read on the first render and kept
 * in state; `Verification` then takes it out of the address before the request. The router re-matches
 * on that change, and the page carries on with the token it already has.
 */
function VerifyPage(): ReactElement {
  useDocumentTitle(m.login_page_title());
  // Read once and never set: after the first render the address no longer has it.
  // oxlint-disable-next-line react/hook-use-state
  const [token] = useState(tokenInAddress);
  const [attempt, setAttempt] = useState(0);
  const retry = useCallback(() => {
    setAttempt((count) => count + 1);
  }, []);
  return (
    <CenteredPage corner={LocaleSwitcher}>
      <Verification key={attempt} token={token} onRetry={retry} />
    </CenteredPage>
  );
}

export { VerifyPage };
