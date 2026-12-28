import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import type { ButtonVariant } from "@/ui/buttonStyles.ts";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

interface WhatsAppLinkProps {
  url: string;
  variant: ButtonVariant;
  /** What it does, when that is more than opening the conversation. */
  label?: string;
}

/** Opens the client's conversation, in another tab: the studio comes back to the session. */
function WhatsAppLink({ url, variant, label = m.session_whatsapp() }: WhatsAppLinkProps): ReactElement {
  return (
    <a
      href={url}
      target="_blank"
      rel="noopener noreferrer"
      className={linkButtonStyles(variant, "max-w-full shrink py-1 whitespace-normal")}
    >
      {label} <span className="sr-only">{m.session_new_tab()}</span>
    </a>
  );
}

export { WhatsAppLink };
