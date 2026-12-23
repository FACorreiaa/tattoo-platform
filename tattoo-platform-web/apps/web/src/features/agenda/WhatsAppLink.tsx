import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import type { ButtonVariant } from "@/ui/buttonStyles.ts";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

/** Opens the client's conversation, in another tab: the studio comes back to the session. */
function WhatsAppLink({ url, variant }: { url: string; variant: ButtonVariant }): ReactElement {
  return (
    <a href={url} target="_blank" rel="noopener noreferrer" className={linkButtonStyles(variant)}>
      {m.session_whatsapp()} <span className="sr-only">{m.session_new_tab()}</span>
    </a>
  );
}

export { WhatsAppLink };
