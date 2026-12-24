import type { ReactElement } from "react";

import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { useConnectCalendar } from "./useConnectCalendar.ts";

/** The way to Google, to connect or to connect again. */
function ConnectButton({ studioSlug, children }: { studioSlug: string; children: string }): ReactElement {
  const { connect, isPending, failure } = useConnectCalendar(studioSlug);
  return (
    <div className="flex flex-col items-start gap-4">
      {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
      <Button variant="secondary" isPending={isPending} onPress={connect}>
        {children}
      </Button>
    </div>
  );
}

export { ConnectButton };
