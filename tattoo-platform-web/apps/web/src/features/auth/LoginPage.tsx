import type { ReactElement } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import { LoginForm } from "./LoginForm.tsx";

/**
 * "Check your email": the same words for every well-formed address, so nobody learns which ones exist.
 * Focus moves to the heading, so a screen reader announces the change.
 */
function Sent({ email, onBack }: { email: string; onBack: () => void }): ReactElement {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  return (
    <>
      <div className="flex flex-col gap-4">
        <h1 ref={heading} tabIndex={-1} className={PAGE_TITLE}>
          {m.login_sent_title()}
        </h1>
        <p className="text-base break-words text-muted-foreground">{m.login_sent_body({ email })}</p>
      </div>
      <div>
        <Button variant="ghost" onPress={onBack}>
          {m.login_use_another_email()}
        </Button>
      </div>
    </>
  );
}

/** `/login`: an email field, then "check your email". No password, and nothing said about accounts. */
function LoginPage(): ReactElement {
  useDocumentTitle(m.login_page_title());
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const showForm = useCallback(() => {
    setSent(false);
  }, []);
  const showSent = useCallback(() => {
    setSent(true);
  }, []);
  return (
    <CenteredPage corner={LocaleSwitcher}>
      {sent ? (
        <Sent email={email.trim()} onBack={showForm} />
      ) : (
        <>
          <div className="flex flex-col gap-4">
            <h1 className={PAGE_TITLE}>{m.login_title()}</h1>
            <p className="text-base text-muted-foreground">{m.login_lead()}</p>
          </div>
          <LoginForm email={email} onEmail={setEmail} onSent={showSent} />
        </>
      )}
    </CenteredPage>
  );
}

export { LoginPage };
