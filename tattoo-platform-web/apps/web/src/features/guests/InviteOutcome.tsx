import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { InviteResult } from "./guestQueries.ts";

/** The sign-in page, the same link the invitation email carries: the guest asks for a link there with their email. */
function signInLink(): string {
  return `${globalThis.location.origin}/login`;
}

/** The email did not go out: the spot exists, so the owner sends the sign-in link themselves. */
function LinkToShare({ email }: { email: string }): ReactElement {
  const [copied, setCopied] = useState(false);
  const link = signInLink();
  const copy = useCallback(() => {
    async function write(): Promise<void> {
      try {
        await navigator.clipboard.writeText(link);
        setCopied(true);
      } catch {
        // No clipboard here (or no permission): the link stays in the field to copy by hand.
      }
    }
    void write();
  }, [link]);
  return (
    <div className="flex flex-col gap-4">
      <p className="text-base text-foreground">{m.invite_email_failed({ email })}</p>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
        <TextField label={m.invite_link_label()} value={link} isReadOnly className="min-w-0 flex-1" />
        <Button onPress={copy}>{m.invite_copy()}</Button>
      </div>
      {copied ? <p className="text-sm text-muted-foreground">{m.invite_copied()}</p> : undefined}
    </div>
  );
}

/**
 * Said after an invitation, inside the form's live region: that the email went out, or, if it did not,
 * the link to send by hand.
 */
function InviteOutcome({ outcome }: { outcome: InviteResult }): ReactElement {
  return (
    <div className="border-t border-border pt-6">
      {outcome.emailSent ? (
        <p className="text-base text-foreground">{m.invite_sent({ email: outcome.spot.email })}</p>
      ) : (
        <LinkToShare email={outcome.spot.email} />
      )}
    </div>
  );
}

export { InviteOutcome };
