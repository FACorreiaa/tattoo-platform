import type { ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { loadPrivacyDialog } from "./loadPrivacyDialog.ts";
import type { PrivacyDialog } from "./PrivacyDialog.tsx";

/** Moves focus to what took the place of the button that had it. */
function takeFocus(element: HTMLElement | null): void {
  element?.focus();
}

/**
 * "Privacidade", which opens the studio's own text. The dialog's code is fetched when it is first pressed; if it
 * does not arrive, the text shows here on the page instead.
 */
function PrivacyText({ text }: { text: string }): ReactElement {
  const button = useRef<HTMLButtonElement>(null);
  const [component, setComponent] = useState<typeof PrivacyDialog>();
  const [isOpen, setIsOpen] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [isFailed, setIsFailed] = useState(false);
  const press = useCallback(() => {
    if (component !== undefined) {
      setIsOpen(true);
      return;
    }
    setIsLoading(true);
    void (async () => {
      try {
        const loaded = await loadPrivacyDialog();
        setComponent(() => loaded.PrivacyDialog);
        setIsOpen(true);
      } catch {
        setIsFailed(true);
      }
      setIsLoading(false);
    })();
  }, [component]);
  if (isFailed) {
    return (
      <p ref={takeFocus} tabIndex={-1} className="w-full text-base wrap-anywhere whitespace-pre-line">
        {text}
      </p>
    );
  }
  const Dialog = component;
  return (
    <>
      <Button ref={button} aria-haspopup="dialog" aria-expanded={isOpen} isPending={isLoading} onPress={press}>
        {m.intake_privacy()}
      </Button>
      {Dialog !== undefined && <Dialog text={text} isOpen={isOpen} onOpenChange={setIsOpen} returnFocusRef={button} />}
    </>
  );
}

export { PrivacyText };
