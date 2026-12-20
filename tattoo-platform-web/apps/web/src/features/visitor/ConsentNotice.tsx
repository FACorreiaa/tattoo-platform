import type { ReactElement } from "react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

interface ConsentNoticeProps {
  /** The studio's name: the notice says who would see what. */
  studio: string;
  onAccept: () => void;
  onLater: () => void;
  /** The grant is on its way. */
  isPending: boolean;
  /** The grant did not go through. */
  failed: boolean;
}

/**
 * The insights notice (`insights-v1`), for a visitor who came by a personal link and was never asked. It
 * names the studio, says what it would see (the styles and work viewed) and how to stop. Nothing is
 * shared until "Aceitar". Pinned to the foot of the screen, over the page, in its own chunk.
 */
function ConsentNotice({ studio, onAccept, onLater, isPending, failed }: ConsentNoticeProps): ReactElement {
  return (
    <div className="fixed inset-x-0 bottom-0 z-40 border-t border-input bg-popover px-4 py-4 text-popover-foreground shadow-lg sm:px-6">
      <Alert className="mx-auto max-w-page flex-col gap-4">
        <div className="flex max-w-(--container-prose) flex-col gap-1">
          <AlertTitle className="text-base">{m.visitor_notice_title({ studio })}</AlertTitle>
          <AlertDescription className="text-muted-foreground">{m.visitor_notice_body({ studio })}</AlertDescription>
        </div>
        {failed && <ErrorNote>{m.visitor_notice_failed()}</ErrorNote>}
        <div className="flex flex-wrap gap-2">
          <Button variant="primary" isPending={isPending} onPress={onAccept}>
            {m.visitor_notice_accept()}
          </Button>
          <Button onPress={onLater}>{m.visitor_notice_later()}</Button>
        </div>
      </Alert>
    </div>
  );
}

export type { ConsentNoticeProps };
export { ConsentNotice };
