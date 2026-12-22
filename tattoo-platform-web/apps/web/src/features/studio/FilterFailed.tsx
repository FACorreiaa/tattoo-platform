import { useRouter } from "@tanstack/react-router";
import type { ReactElement, RefObject } from "react";
import { useCallback, useLayoutEffect, useRef } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

interface FilterFailedProps {
  /** Which failure this is: a new one is announced again. */
  failure: number | undefined;
  pending: boolean;
  /** Where focus goes when the retry works and its button goes away. */
  focusAfter: RefObject<HTMLButtonElement | null>;
}

/** The page the URL asks for did not load: said, with a way to ask for the same address again. */
function FilterFailed({ failure, pending, focusAfter }: FilterFailedProps): ReactElement {
  const router = useRouter();
  const retry = useCallback(() => {
    void router.invalidate();
  }, [router]);
  const button = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    const pressed = button.current;
    const after = focusAfter;
    return () => {
      if (pressed !== null && document.activeElement === pressed) {
        after.current?.focus();
      }
    };
  }, [focusAfter]);
  return (
    <div className="flex flex-col items-start gap-2">
      <ErrorNote key={failure}>{m.studio_gallery_filter_failed()}</ErrorNote>
      <Button ref={button} isPending={pending} onPress={retry}>
        {m.common_retry()}
      </Button>
    </div>
  );
}

export { FilterFailed };
