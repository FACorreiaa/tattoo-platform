import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { News } from "./clientNews.ts";
import { PreparedMessage } from "./PreparedMessage.tsx";
import { useClientMessage } from "./useClientMessage.ts";

/**
 * Tells a client without an email what the studio did. The message has a private link, minted when it is asked for,
 * so it is asked for only on a press, and once: then it stays, to be read, sent or copied.
 */
function TellClient({ news }: { news: News }): ReactElement {
  const { prepare, isPending, message, failure } = useClientMessage(news);
  if (message !== undefined) {
    return <PreparedMessage message={message} />;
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
