import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { DeclineRequest } from "./DeclineRequest.tsx";
import { MoveButton } from "./MoveButton.tsx";
import { whenText } from "./sessionText.ts";
import { useAnswerHere } from "./useAnswerHere.ts";
import type { OneSession } from "./useSession.ts";
import type { SessionDesk } from "./useSessionDesk.ts";
import { WhatsAppLink } from "./WhatsAppLink.tsx";

interface RequestButtonsProps extends OneSession {
  desk: SessionDesk;
}

/** The answer to a request: yes, no, or another time, which leaves it to be answered. */
function RequestButtons({ session, agenda, desk }: RequestButtonsProps): ReactElement {
  const { confirm, isConfirming, fateOf, answered, over } = useAnswerHere(session.id, agenda, desk);
  const { whatsappUrl } = session;
  return (
    <div className="flex flex-wrap gap-3">
      <Button variant="primary" isPending={isConfirming} onPress={confirm}>
        {m.request_confirm()}
      </Button>
      <DeclineRequest
        request={session}
        when={whenText(session, agenda.timeZone, agenda.today)}
        fateOf={fateOf}
        onDeclined={answered}
        onOver={over}
      />
      <MoveButton desk={desk} />
      {whatsappUrl === undefined ? undefined : <WhatsAppLink url={whatsappUrl} variant="ghost" />}
    </div>
  );
}

export { RequestButtons };
