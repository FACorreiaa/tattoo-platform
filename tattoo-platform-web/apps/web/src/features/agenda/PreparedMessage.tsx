import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { copyText } from "@/lib/copyText.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import type { ButtonVariant } from "@/ui/buttonStyles.ts";

import type { AppointmentMessage } from "./clientNews.ts";
import { takeFocus } from "./takeFocus.ts";
import { WhatsAppLink } from "./WhatsAppLink.tsx";

interface PreparedMessageProps {
  message: AppointmentMessage;
  /** Of sending it by WhatsApp. */
  variant: ButtonVariant;
}

/** The message as it is sent, WhatsApp with it typed in when there is a phone, and "Copiar texto". */
function PreparedMessage({ message: { text, whatsappUrl }, variant }: PreparedMessageProps): ReactElement {
  const [copied, setCopied] = useState<boolean>();
  const copy = useCallback(() => {
    void (async () => {
      setCopied(await copyText(text));
    })();
  }, [text]);
  return (
    <div ref={takeFocus} tabIndex={-1} className="flex flex-col gap-3">
      <p>{whatsappUrl === undefined ? m.session_message_no_phone() : m.session_message_link()}</p>
      <p className="border-y border-border py-3 wrap-anywhere whitespace-pre-line select-all">{text}</p>
      <div className="flex flex-wrap gap-3">
        {whatsappUrl === undefined ? undefined : (
          <WhatsAppLink url={whatsappUrl} variant={variant} label={m.session_message_whatsapp()} />
        )}
        <Button onPress={copy}>{m.inbox_copy()}</Button>
      </div>
      <output className="text-sm text-muted-foreground empty:hidden">
        {copied === true ? m.inbox_copied() : undefined}
        {copied === false ? m.session_message_copy_failed() : undefined}
      </output>
    </div>
  );
}

export { PreparedMessage };
