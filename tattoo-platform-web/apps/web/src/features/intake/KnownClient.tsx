import type { ReactElement } from "react";

import type { Visitor } from "@/features/visitor/useVisitor.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

/** A client the studio knows: no contact details to ask for, and a way out for anyone else on their link. */
function KnownClient({ client, onNotMe }: { client: Visitor; onNotMe: () => void }): ReactElement {
  const { firstName } = client;
  return (
    <div className="flex flex-col items-start gap-4">
      <p className="text-base">{m.intake_known_body()}</p>
      <Button onPress={onNotMe}>
        {firstName === undefined ? m.intake_known_not_me_nameless() : m.intake_known_not_me({ name: firstName })}
      </Button>
    </div>
  );
}

export { KnownClient };
