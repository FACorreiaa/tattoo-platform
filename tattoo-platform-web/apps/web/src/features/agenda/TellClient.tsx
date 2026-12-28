import type { ReactElement } from "react";

import { useIsGuest } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import type { ButtonVariant } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { News } from "./clientNews.ts";
import { PreparedMessage } from "./PreparedMessage.tsx";
import { useClientMessage } from "./useClientMessage.ts";

interface TellClientProps {
  news: News;
  /** How much the message weighs once it is there: `primary` where it is the view's main action. */
  variant?: ButtonVariant;
}

/**
 * What staff send a client without an email about what the studio did. The message has a private link, minted when it is asked for,
 * so it is asked for only on a press, and once: then it stays, to be read, sent or copied.
 */
function StaffMessage({ news, variant }: Required<TellClientProps>): ReactElement {
  const { prepare, isPending, message, failure } = useClientMessage(news);
  if (message !== undefined) {
    return <PreparedMessage message={message} variant={variant} />;
  }
  return (
    <div className="flex flex-col items-start gap-3">
      <p>{m.session_message_lead()}</p>
      {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
      <Button isPending={isPending} onPress={prepare}>
        {m.session_message_prepare()}
      </Button>
    </div>
  );
}

/** A client without an email has to be told by hand: staff with a message, and a guest, who has none, in their words. */
function TellClient({ news, variant = "primary" }: TellClientProps): ReactElement {
  return useIsGuest() ? <p>{m.session_tell_guest()}</p> : <StaffMessage news={news} variant={variant} />;
}

export { TellClient };
