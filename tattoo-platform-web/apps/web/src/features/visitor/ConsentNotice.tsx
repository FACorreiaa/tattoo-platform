import type { ReactElement } from "react";
import { useLayoutEffect, useMemo, useRef, useState } from "react";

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
 *
 * It would hide the footer's own controls (WCAG 2.2, Focus Not Obscured), so it also renders a spacer as
 * tall as itself at the end of the footer row: the page can scroll until the footer clears the notice.
 */
function ConsentNotice({ studio, onAccept, onLater, isPending, failed }: ConsentNoticeProps): ReactElement {
  const notice = useRef<HTMLDivElement>(null);
  const [height, setHeight] = useState(0);
  const spacerStyle = useMemo(() => ({ height }), [height]);
  useLayoutEffect(() => {
    const element = notice.current;
    if (element === null) {
      return undefined;
    }
    const measure = (): void => {
      setHeight(element.offsetHeight);
    };
    measure();
    if (typeof ResizeObserver === "undefined") {
      return undefined;
    }
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => {
      observer.disconnect();
    };
  }, []);
  return (
    <>
      {/* Its own row of the footer's wrapping flex: `w-full` forces it below the footer's controls. */}
      <div aria-hidden="true" data-testid="consent-notice-spacer" className="w-full" style={spacerStyle} />
      <div
        ref={notice}
        className="fixed inset-x-0 bottom-0 z-40 border-t border-input bg-popover px-4 py-4 text-popover-foreground shadow-lg sm:px-6"
      >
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
    </>
  );
}

export type { ConsentNoticeProps };
export { ConsentNotice };
