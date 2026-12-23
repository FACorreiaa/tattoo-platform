import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { copyText } from "@/lib/copyText.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import type { Intake } from "./intakeQueries.ts";

/** Opens the app the visitor is answered in, in a new tab: the card stays, to be marked as replied. */
function ReplyLink({ href, children }: { href: string; children: string }): ReactElement {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={linkButtonStyles("primary")}>
      {children}
    </a>
  );
}

/** Instagram, when the visitor gave a handle, and "Copiar texto". Copies the reply and says so; where the clipboard is refused, shows it to copy by hand. */
function CopyReply({ text, instagramUrl }: { text: string; instagramUrl?: string | undefined }): ReactElement {
  const [copied, setCopied] = useState<boolean>();
  const copy = useCallback(() => {
    void (async () => {
      setCopied(await copyText(text));
    })();
  }, [text]);
  return (
    <div>
      <div className="flex flex-wrap gap-3">
        {instagramUrl === undefined ? undefined : <ReplyLink href={instagramUrl}>{m.inbox_open_instagram()}</ReplyLink>}
        <Button variant={instagramUrl === undefined ? "primary" : "ghost"} onPress={copy}>
          {m.inbox_copy()}
        </Button>
      </div>
      <output className="block text-sm text-muted-foreground">
        {copied === undefined ? undefined : (
          <span className="block pt-3">{copied ? m.inbox_copied() : m.inbox_copy_manual()}</span>
        )}
      </output>
      {copied === false ? (
        <p className="mt-3 max-w-(--container-prose) rounded-md bg-card p-4 text-base wrap-anywhere whitespace-pre-line text-foreground select-all">
          {text}
        </p>
      ) : undefined}
    </div>
  );
}

/**
 * The card's one primary action: WhatsApp with the reply written, else Instagram (which takes no text, so there
 * is one to copy), else the text alone. None of them changes the request's status: that is the studio's to say.
 */
function IntakeReply({ quote }: { quote: Intake["quote"] }): ReactElement {
  const { text, whatsappUrl, instagramUrl } = quote;
  if (whatsappUrl !== undefined) {
    return (
      <div>
        <ReplyLink href={whatsappUrl}>{m.inbox_reply_whatsapp()}</ReplyLink>
      </div>
    );
  }
  return <CopyReply text={text} instagramUrl={instagramUrl} />;
}

export { IntakeReply };
