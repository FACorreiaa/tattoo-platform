import { useCallback, useEffect, useRef, useState } from "react";

/** The page's heading, where focus goes when a service is archived and its row is gone. */
const SERVICES_HEADING_ID = "services-title";
const ADD_BUTTON_ID = "services-add";
/** The form for a service that is not there yet, in place of an id. */
const NEW = "new";

function editButtonId(serviceId: string): string {
  return `service-${serviceId}-edit`;
}

interface OpenService {
  /** The id of the service whose form is open, or `NEW`; undefined when none is. One at a time. */
  open: string | undefined;
  show: (service: string) => void;
  /** Closes the form and gives focus to `focusId`: by default, what opened it. */
  close: (focusId?: string) => void;
}

/** Which service's form is open, in place of its row, and where focus goes once it closes. */
function useOpenService(): OpenService {
  const [open, setOpen] = useState<string>();
  const focusAfter = useRef<string>(undefined);
  useEffect(() => {
    if (open === undefined && focusAfter.current !== undefined) {
      document.querySelector<HTMLElement>(`#${CSS.escape(focusAfter.current)}`)?.focus();
      focusAfter.current = undefined;
    }
  }, [open]);
  const close = useCallback(
    (focusId?: string) => {
      if (open !== undefined) {
        focusAfter.current = focusId ?? (open === NEW ? ADD_BUTTON_ID : editButtonId(open));
      }
      setOpen(undefined);
    },
    [open],
  );
  return { open, show: setOpen, close };
}

export type { OpenService };
export { ADD_BUTTON_ID, editButtonId, NEW, SERVICES_HEADING_ID, useOpenService };
