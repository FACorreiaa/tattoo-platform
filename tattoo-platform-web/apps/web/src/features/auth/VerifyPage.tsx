import { Link, useNavigate } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { useCallback, useState } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import { removeTokenFromAddress, tokenInAddress, verifyOnce } from "./verifyLink.ts";

type Shown = "ready" | "pending" | "invalid" | "failed";

function Message({ title, body, children }: { title: string; body: string; children: ReactNode }): ReactElement {
  return (
    <>
      <div className="flex flex-col gap-4">
        <h1 className={PAGE_TITLE}>{title}</h1>
        <p className="text-base text-muted-foreground">{body}</p>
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

function VerifyStep({ shown, onSignIn }: { shown: Shown; onSignIn: () => void }): ReactElement {
  if (shown === "ready") {
    return (
      <Message title={m.verify_ready_title()} body={m.verify_ready_body()}>
        <Button variant="primary" onPress={onSignIn}>
          {m.verify_sign_in()}
        </Button>
      </Message>
    );
  }
  if (shown === "pending") {
    return <output className="text-lg text-muted-foreground">{m.verify_pending()}</output>;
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
        <Button variant="primary" onPress={onSignIn}>
          {m.common_retry()}
        </Button>
        <NewLinkAction variant="ghost" />
      </div>
    </Message>
  );
}

/**
 * `/auth/verify?token=…`, the page the email links to. Nothing is sent until the person presses sign in:
 * mail scanners open links to check them, and a request on load would let one spend the single-use link
 * before its owner does. The token is read on the first render and kept in state. It stays in the address
 * until the server answers that the link is used up (signed in, or expired or already used), so a reload
 * before then, or after a network failure, still works; then it is taken out of the address and history.
 * `verifyOnce` makes a double press send one request.
 */
function VerifyPage(): ReactElement {
  useDocumentTitle(m.login_page_title());
  const navigate = useNavigate();
  // Read once and never set: after the press the address no longer has it.
  // oxlint-disable-next-line react/hook-use-state
  const [token] = useState(tokenInAddress);
  const [shown, setShown] = useState<Shown>(token === undefined ? "invalid" : "ready");

  const signIn = useCallback(async (): Promise<void> => {
    if (token === undefined) {
      return;
    }
    setShown("pending");
    const outcome = await verifyOnce(token);
    if (outcome === "failed") {
      // The link is unspent: keep it in the address so a reload can still use it.
      setShown(outcome);
      return;
    }
    removeTokenFromAddress();
    if (outcome === "signed-in") {
      await navigate({ to: "/app", replace: true });
    } else {
      setShown(outcome);
    }
  }, [token, navigate]);
  const press = useCallback(() => {
    void signIn();
  }, [signIn]);

  return (
    <CenteredPage corner={LocaleSwitcher}>
      <VerifyStep shown={shown} onSignIn={press} />
    </CenteredPage>
  );
}

export { VerifyPage };
