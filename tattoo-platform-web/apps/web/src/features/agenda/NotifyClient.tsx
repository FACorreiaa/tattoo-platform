import type { ReactElement } from "react";

import { useIsGuest } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";

import type { Reach } from "./clientNews.ts";

interface NotifyClientProps {
  /** How this client would hear of it; undefined when there is nothing to tell, and then this shows nothing. */
  reach: Reach | undefined;
  isSelected: boolean;
  onChange: (isSelected: boolean) => void;
}

/** "Avisar o cliente", or, for one without an email, who tells them. */
function NotifyClient({ reach, isSelected, onChange }: NotifyClientProps): ReactElement | undefined {
  const isGuest = useIsGuest();
  if (reach === undefined) {
    return undefined;
  }
  return reach === "hand" ? (
    <p className="text-base text-muted-foreground">{isGuest ? m.session_tell_guest() : m.session_tell_hand()}</p>
  ) : (
    <div>
      <Checkbox
        label={m.session_tell()}
        description={reach === "mail" ? m.session_tell_mail() : m.session_tell_maybe()}
        isSelected={isSelected}
        onChange={onChange}
      />
    </div>
  );
}

export { NotifyClient };
