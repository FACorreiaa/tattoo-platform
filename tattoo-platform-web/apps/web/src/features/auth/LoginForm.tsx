import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useRef, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { looksLikeEmail, requestLink } from "./requestLink.ts";

type Problem = "invalid" | "failed" | "too-many" | undefined;

interface LoginFormProps {
  /** Kept by the page, so "use another email" comes back with the address already typed. */
  email: string;
  onEmail: (value: string) => void;
  onSent: () => void;
}

/**
 * The email field and "send link". A malformed address is caught here and says so: that reveals
 * nothing about accounts. A failed request says so too, and so does one refused because this connection
 * asked too often (that depends on the connection, not the address); any accepted one moves on to
 * "check your email".
 */
function LoginForm({ email, onEmail, onSent }: LoginFormProps): ReactElement {
  const [problem, setProblem] = useState<Problem>(undefined);
  const [pending, setPending] = useState(false);
  const field = useRef<HTMLInputElement>(null);

  const send = useCallback(async () => {
    const address = email.trim();
    if (!looksLikeEmail(address)) {
      setProblem("invalid");
      field.current?.focus();
      return;
    }
    setPending(true);
    const outcome = await requestLink(address);
    setPending(false);
    if (outcome === "sent") {
      onSent();
    } else {
      setProblem(outcome);
    }
  }, [email, onSent]);

  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      void send();
    },
    [send],
  );

  const change = useCallback(
    (value: string) => {
      onEmail(value);
      setProblem(undefined);
    },
    [onEmail],
  );

  return (
    <form noValidate className="flex flex-col gap-6" onSubmit={submit}>
      <TextField
        label={m.login_email_label()}
        type="email"
        name="email"
        autoComplete="email"
        validationBehavior="aria"
        value={email}
        onChange={change}
        error={problem === "invalid" ? m.login_email_invalid() : undefined}
        inputRef={field}
      />
      {problem === "failed" ? <ErrorNote>{m.login_send_failed()}</ErrorNote> : undefined}
      {problem === "too-many" ? <ErrorNote>{m.login_too_many()}</ErrorNote> : undefined}
      <div>
        <Button type="submit" variant="primary" isPending={pending} className="w-full sm:w-auto">
          {m.login_submit()}
        </Button>
      </div>
    </form>
  );
}

export { LoginForm };
