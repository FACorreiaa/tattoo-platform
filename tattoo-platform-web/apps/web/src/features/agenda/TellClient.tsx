import type { ReactElement } from "react";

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
 * Tells a client without an email what the studio did. The message has a private link, minted when it is asked for,
 * so it is asked for only on a press, and once: then it stays, to be read, sent or copied.
 */
function TellClient({ news, variant = "primary" }: TellClientProps): ReactElement {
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

export { TellClient };
